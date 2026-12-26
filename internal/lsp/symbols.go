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
			_, end := b.blockRange(node.Token, token.END_DEFINE)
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
			start, end := b.blockRange(node.Token, token.END_EACH)
			loopScope := b.newScope(scope, start, end)
			if tok, ok := b.findIdentifier(node.Token.Span.End, node.ItemName, node.Token.Line); ok {
				b.addSymbol(loopScope, node.ItemName, 13, "variable "+node.ItemName, tok, true)
			}
			b.walkStatements(node.Body, loopScope)
		case *ast.LoopBlockNode:
			start, end := b.blockRange(node.Token, token.END_REPEAT)
			loopScope := b.newScope(scope, start, end)
			b.walkStatements(node.Body, loopScope)
		case *ast.IfConditionNode:
			consStart, consEnd, altStart, altEnd, hasAlt := b.ifBranchRanges(node.Token)
			consScope := b.newScope(scope, consStart, consEnd)
			b.walkStatements(node.Consequent, consScope)
			if hasAlt && len(node.Alternative) > 0 {
				altScope := b.newScope(scope, altStart, altEnd)
				b.walkStatements(node.Alternative, altScope)
			}
		case *ast.TryStatement:
			bodyStart, end := b.tryBodyRange(node.Token)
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

func isBlockOpener(typ token.Type) bool {
	switch typ {
	case token.DEFINE, token.FOR_EACH, token.LOOP_START, token.LOOP_UNTIL, token.IF_CONDITION, token.TRY:
		return true
	}
	return false
}

func isBlockCloser(typ token.Type) bool {
	switch typ {
	case token.END_DEFINE, token.END_EACH, token.END_REPEAT, token.END_CHECK, token.END_TRY, token.END_BLOCK:
		return true
	}
	return false
}

func (b *symbolBuilder) blockRange(start token.Token, closer token.Type) (int, int) {
	bodyStart := b.nextStatementStart(start.Span.End)
	depth := 1
	for _, tok := range b.tokens {
		if tok.Span.Start < start.Span.End {
			continue
		}
		if isBlockOpener(tok.Type) {
			depth++
			continue
		}
		if isBlockCloser(tok.Type) {
			if depth == 1 && (tok.Type == closer || tok.Type == token.END_BLOCK) {
				return bodyStart, tok.Span.Start
			}
			depth--
			if depth == 0 {
				return bodyStart, tok.Span.Start
			}
		}
	}
	return bodyStart, len(b.text)
}

func (b *symbolBuilder) ifBranchRanges(start token.Token) (consStart, consEnd, altStart, altEnd int, hasAlt bool) {
	consStart = b.nextStatementStart(start.Span.End)
	consEnd = len(b.text)
	altEnd = len(b.text)
	depth := 1
	for _, tok := range b.tokens {
		if tok.Span.Start < start.Span.End {
			continue
		}
		if isBlockOpener(tok.Type) {
			depth++
			continue
		}
		if depth == 1 && !hasAlt && (tok.Type == token.ELSE || tok.Type == token.ELSE_IF) {
			consEnd = tok.Span.Start
			hasAlt = true
			if tok.Type == token.ELSE {
				altStart = b.nextStatementStart(tok.Span.End)
			} else {
				altStart = tok.Span.Start
			}
			continue
		}
		if isBlockCloser(tok.Type) {
			if depth == 1 && (tok.Type == token.END_CHECK || tok.Type == token.END_BLOCK) {
				if !hasAlt {
					consEnd = tok.Span.Start
				} else {
					altEnd = tok.Span.Start
				}
				return consStart, consEnd, altStart, altEnd, hasAlt
			}
			depth--
			if depth == 0 {
				if !hasAlt {
					consEnd = tok.Span.Start
				} else {
					altEnd = tok.Span.Start
				}
				return consStart, consEnd, altStart, altEnd, hasAlt
			}
		}
	}
	return consStart, consEnd, altStart, altEnd, hasAlt
}

func (b *symbolBuilder) tryBodyRange(start token.Token) (int, int) {
	bodyStart := b.nextStatementStart(start.Span.End)
	depth := 1
	for _, tok := range b.tokens {
		if tok.Span.Start < start.Span.End {
			continue
		}
		if isBlockOpener(tok.Type) {
			depth++
			continue
		}
		if depth == 1 && tok.Type == token.ON_ERROR {
			return bodyStart, tok.Span.Start
		}
		if isBlockCloser(tok.Type) {
			depth--
			if depth == 0 {
				return bodyStart, tok.Span.Start
			}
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
		if isBlockOpener(tok.Type) {
			depth++
			continue
		}
		if tok.Type == token.ON_ERROR && depth == 1 && handler.Type == "" {
			handler = tok
			continue
		}
		if isBlockCloser(tok.Type) {
			if depth == 1 && (tok.Type == token.END_TRY || tok.Type == token.END_BLOCK) {
				return handler, tok.Span.Start
			}
			depth--
			if depth == 0 {
				return handler, tok.Span.Start
			}
		}
	}
	return handler, end
}

func (b *symbolBuilder) nextStatementStart(offset int) int {
	for _, tok := range b.tokens {
		if tok.Span.Start >= offset && tok.Type == token.DELIMITER {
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
