package lsp

import (
	"strings"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/token"
)

type symbolTable struct {
	symbols []symbolDef
	root    *symbolScope
}

type symbolScope struct {
	start    int
	end      int
	parent   *symbolScope
	symbols  []*symbolDef
	children []*symbolScope
}

func parseSymbolTable(text string) (*symbolTable, bool) {
	p := parser.New(lexer.New(text))
	program := p.ParseProgram()
	if len(p.Errors) != 0 {
		return nil, false
	}

	tokens := lexTokens(text)
	root := &symbolScope{end: len(text)}
	table := &symbolTable{root: root}
	builder := symbolBuilder{text: text, tokens: tokens, table: table}
	builder.walkStatements(program.Statements, root)
	return table, true
}

type symbolBuilder struct {
	text   string
	tokens []token.Token
	table  *symbolTable
}

func (b *symbolBuilder) walkStatements(statements []ast.Statement, scope *symbolScope) {
	for _, statement := range statements {
		switch node := statement.(type) {
		case *ast.VarDeclarationNode:
			if tok, ok := b.findIdentifier(node.Token.Span.End, node.Name, node.Token.Line); ok {
				b.addSymbol(scope, node.Name, 13, "variable "+node.Name, tok, false)
			}
		case *ast.FunctionDefinition:
			nameToken, ok := b.findIdentifier(node.Token.Span.End, node.Name, node.Token.Line)
			if ok {
				b.addSymbol(scope, node.Name, 12, sourceLine(b.text, node.Token.Line), nameToken, true)
			}
			_, end := b.blockRange(node.Token, token.END_DEFINE, token.DEFINE)
			functionScope := b.newScope(scope, node.Token.Span.Start, end)
			cursor := node.Token.Span.End
			if ok {
				cursor = nameToken.Span.End
			}
			for _, name := range node.Params {
				paramToken, found := b.findIdentifier(cursor, name, node.Token.Line)
				if !found {
					continue
				}
				b.addSymbol(functionScope, name, 13, "parameter "+name, paramToken, true)
				cursor = paramToken.Span.End
			}
			b.walkStatements(node.Body, functionScope)
		case *ast.ForEachStatement:
			start, end := b.blockRange(node.Token, token.END_EACH, token.FOR_EACH)
			loopScope := b.newScope(scope, start, end)
			if tok, ok := b.findIdentifier(node.Token.Span.End, node.ItemName, node.Token.Line); ok {
				b.addSymbol(loopScope, node.ItemName, 13, "variable "+node.ItemName, tok, true)
			}
			b.walkStatements(node.Body, loopScope)
		case *ast.LoopBlockNode:
			start, end := b.blockRange(node.Token, token.END_REPEAT, token.LOOP_START, token.LOOP_UNTIL)
			loopScope := b.newScope(scope, start, end)
			b.walkStatements(node.Body, loopScope)
		case *ast.IfConditionNode:
			start, end := b.blockRange(node.Token, token.END_CHECK, token.IF_CONDITION)
			blockScope := b.newScope(scope, start, end)
			b.walkStatements(node.Consequent, blockScope)
			b.walkStatements(node.Alternative, blockScope)
		case *ast.TryStatement:
			bodyStart, end := b.blockRange(node.Token, token.ON_ERROR, token.TRY)
			bodyScope := b.newScope(scope, bodyStart, end)
			b.walkStatements(node.Body, bodyScope)
			handlerToken, handlerEnd := b.tryHandlerRange(node.Token)
			handlerStart := handlerToken.Span.Start
			handlerScope := b.newScope(scope, handlerStart, handlerEnd)
			if node.ErrorName != "" {
				if tok, ok := b.findIdentifier(handlerToken.Span.End, node.ErrorName, handlerToken.Line); ok {
					b.addSymbol(handlerScope, node.ErrorName, 13, "variable "+node.ErrorName, tok, true)
				}
			}
			b.walkStatements(node.Handler, handlerScope)
		}
	}
}

func (b *symbolBuilder) addSymbol(scope *symbolScope, name string, kind int, signature string, tok token.Token, alwaysVisible bool) {
	pos := positionAtOffset(b.text, tok.Span.Start)
	sym := &symbolDef{
		name:          name,
		kind:          kind,
		signature:     strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(signature), ".")),
		line:          pos.Line,
		col:           pos.Character,
		offset:        tok.Span.Start,
		alwaysVisible: alwaysVisible,
	}
	scope.symbols = append(scope.symbols, sym)
	b.table.symbols = append(b.table.symbols, *sym)
}

func (b *symbolBuilder) newScope(parent *symbolScope, start, end int) *symbolScope {
	if start < parent.start {
		start = parent.start
	}
	if end > parent.end {
		end = parent.end
	}
	if end < start {
		end = start
	}
	scope := &symbolScope{start: start, end: end, parent: parent}
	parent.children = append(parent.children, scope)
	return scope
}

func (b *symbolBuilder) findIdentifier(start int, name string, line int) (token.Token, bool) {
	for _, tok := range b.tokens {
		if tok.Span.Start < start {
			continue
		}
		if tok.Line != line {
			break
		}
		if tok.Type == token.IDENT && tok.Literal == name {
			return tok, true
		}
	}
	return token.Token{}, false
}

func (b *symbolBuilder) blockRange(start token.Token, closer token.Type, openers ...token.Type) (int, int) {
	bodyStart := b.nextLineStart(start.Span.End)
	depth := 1
	for _, tok := range b.tokens {
		if tok.Span.Start < start.Span.End {
			continue
		}
		if tok.Type == closer {
			depth--
			if depth == 0 {
				return bodyStart, tok.Span.Start
			}
			continue
		}
		if containsTokenType(openers, tok.Type) {
			depth++
		}
	}
	return bodyStart, len(b.text)
}

func (b *symbolBuilder) tryHandlerRange(start token.Token) (token.Token, int) {
	depth := 1
	var handler token.Token
	end := len(b.text)
	for _, tok := range b.tokens {
		if tok.Span.Start < start.Span.End {
			continue
		}
		switch tok.Type {
		case token.TRY:
			depth++
		case token.END_TRY:
			depth--
			if depth == 0 {
				return handler, tok.Span.Start
			}
		case token.ON_ERROR:
			if depth == 1 && handler.Type == "" {
				handler = tok
			}
		}
	}
	return handler, end
}

func (b *symbolBuilder) nextLineStart(offset int) int {
	for _, tok := range b.tokens {
		if tok.Span.Start >= offset && tok.Type == token.DELIMITER && tok.Literal == "\n" {
			return tok.Span.End
		}
	}
	return len(b.text)
}

func lexTokens(text string) []token.Token {
	l := lexer.New(text)
	var tokens []token.Token
	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == token.EOF {
			return tokens
		}
	}
}

func containsTokenType(types []token.Type, target token.Type) bool {
	for _, typ := range types {
		if typ == target {
			return true
		}
	}
	return false
}

func sourceLine(text string, line int) string {
	lines := strings.Split(text, "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	return lines[line-1]
}

func (table *symbolTable) resolve(name string, offset int) (symbolDef, bool) {
	scope := innermostScope(table.root, offset)
	for current := scope; current != nil; current = current.parent {
		var selected *symbolDef
		for _, sym := range current.symbols {
			if sym.name != name || (!sym.alwaysVisible && sym.offset > offset) {
				continue
			}
			if selected == nil || sym.offset > selected.offset {
				selected = sym
			}
		}
		if selected != nil {
			return *selected, true
		}
	}
	return symbolDef{}, false
}

func innermostScope(scope *symbolScope, offset int) *symbolScope {
	for _, child := range scope.children {
		if offset >= child.start && offset <= child.end {
			return innermostScope(child, offset)
		}
	}
	return scope
}
