package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/token"
)

const (
	maxNesting = 1000
	maxErrors  = 50
)

const (
	_ int = iota
	precLowest
	precOr
	precAnd
	precNot
	precEquals
	precCompare
	precSum
	precProduct
	precPrefix
	precIndex
)

var precedences = map[token.Type]int{
	token.OR:            precOr,
	token.AND:           precAnd,
	token.EQUAL:         precEquals,
	token.NOT_EQUAL:     precEquals,
	token.GREATER_THAN:  precCompare,
	token.LESS_THAN:     precCompare,
	token.GREATER_EQUAL: precCompare,
	token.LESS_EQUAL:    precCompare,
	token.PLUS:          precSum,
	token.MINUS:         precSum,
	token.MULTIPLY:      precProduct,
	token.DIVIDE:        precProduct,
	token.MODULO:        precProduct,
	token.LBRACKET:      precIndex,
}

var operators = map[token.Type]string{
	token.OR:            "or",
	token.AND:           "and",
	token.EQUAL:         "==",
	token.NOT_EQUAL:     "!=",
	token.GREATER_THAN:  ">",
	token.LESS_THAN:     "<",
	token.GREATER_EQUAL: ">=",
	token.LESS_EQUAL:    "<=",
	token.PLUS:          "+",
	token.MINUS:         "-",
	token.MULTIPLY:      "*",
	token.DIVIDE:        "/",
	token.MODULO:        "%",
}

type Parser struct {
	l          *lexer.Lexer
	curToken   token.Token
	peekToken  token.Token
	Errors     []string
	ErrorSpans []token.Span
	Incomplete bool

	depth           int
	nestingReported bool
	blockDepth      int
	funcDepth       int

	prefixParseFns map[token.Type]func() ast.Expression
	infixParseFns  map[token.Type]func(ast.Expression) ast.Expression
}

func New(l *lexer.Lexer) *Parser {
	p := &Parser{
		l:      l,
		Errors: []string{},
	}
	p.prefixParseFns = map[token.Type]func() ast.Expression{
		token.IDENT:    p.parseIdentifier,
		token.NUMBER:   p.parseIntegerLiteral,
		token.FLOAT:    p.parseFloatLiteral,
		token.STRING:   p.parseStringLiteral,
		token.TRUE:     p.parseBooleanLiteral,
		token.FALSE:    p.parseBooleanLiteral,
		token.NOTHING:  p.parseNothingLiteral,
		token.MINUS:    p.parsePrefixExpression,
		token.NOT:      p.parsePrefixExpression,
		token.LPAREN:   p.parseGroupedExpression,
		token.LBRACKET: p.parseListLiteral,
		token.LBRACE:   p.parseMapLiteral,
		token.CALL:     p.parseCallExpression,
		token.ASK:      p.parseAskExpression,
	}

	p.infixParseFns = make(map[token.Type]func(ast.Expression) ast.Expression)
	for tt := range operators {
		p.infixParseFns[tt] = p.parseInfixExpression
	}
	p.infixParseFns[token.LBRACKET] = p.parseIndexExpression

	p.nextToken()
	p.nextToken()
	return p
}

func (p *Parser) errorAt(tok token.Token, format string, args ...interface{}) {
	if len(p.Errors) > maxErrors {
		return
	}
	if len(p.Errors) == maxErrors {
		p.Errors = append(p.Errors, "too many errors; fix the ones above first")
		p.ErrorSpans = append(p.ErrorSpans, tok.Span)
		return
	}
	p.Errors = append(p.Errors, fmt.Sprintf("line %d:%d: %s", tok.Line, tok.Col, fmt.Sprintf(format, args...)))
	p.ErrorSpans = append(p.ErrorSpans, tok.Span)
}

func describe(t token.Token) string {
	switch {
	case t.Type == token.EOF:
		return "the end of the file"
	case t.Type == token.DELIMITER && t.Literal == "\n":
		return "the end of the line"
	case t.Type == token.ILLEGAL && t.Literal == "unterminated string":
		return "an unterminated string"
	}
	return fmt.Sprintf("'%s'", t.Literal)
}

func closerText(t token.Type) string {
	switch t {
	case token.END_CHECK:
		return "end check"
	case token.END_REPEAT:
		return "end repeat"
	case token.END_DEFINE:
		return "end define"
	case token.END_EACH:
		return "end each"
	case token.END_TRY:
		return "end try"
	case token.ON_ERROR:
		return "on error"
	}
	return "stop here"
}

func (p *Parser) nextToken() {
	p.curToken = p.peekToken
	p.peekToken = p.l.NextToken()
}

func (p *Parser) skipPeekNewlines() {
	for p.peekToken.Type == token.DELIMITER && p.peekToken.Literal == "\n" {
		p.nextToken()
	}
}

func (p *Parser) enter() bool {
	p.depth++
	if p.depth > maxNesting {
		p.depth--
		if !p.nestingReported {
			p.nestingReported = true
			p.errorAt(p.curToken, "this is nested too deeply (limit %d levels)", maxNesting)
		}
		return false
	}
	return true
}

func (p *Parser) leave() { p.depth-- }

func (p *Parser) ParseProgram() *ast.Program {
	program := &ast.Program{}
	program.Statements = []ast.Statement{}

	for p.curToken.Type != token.EOF && len(p.Errors) <= maxErrors {
		stmt := p.parseStatement()
		if stmt != nil {
			program.Statements = append(program.Statements, stmt)
		}
		p.nextToken()
	}
	return program
}

func (p *Parser) parseStatement() ast.Statement {
	switch p.curToken.Type {
	case token.CREATE_VAR:
		return p.parseVarDeclaration()
	case token.LOOP_START, token.LOOP_UNTIL:
		return p.parseLoopBlock()
	case token.FOR_EACH:
		return p.parseForEach()
	case token.TRY:
		return p.parseTry()
	case token.RAISE:
		return p.parseRaise()
	case token.IF_CONDITION:
		return p.parseIfCondition()
	case token.SHOW:
		return p.parseShow()
	case token.USE:
		return p.parseUse()
	case token.DEFINE:
		return p.parseFunctionDefinition()
	case token.GIVE_BACK:
		return p.parseGiveBack()
	case token.CALL:
		return p.parseCallStatement()
	case token.IDENT:
		if p.peekToken.Type == token.ASSIGN {
			return p.parseAssignment()
		}
		if p.peekToken.Type == token.LBRACKET {
			return p.parseIndexAssignment()
		}
		p.errorAt(p.curToken, "unexpected '%s'; to change a variable write: %s is now <value>.", p.curToken.Literal, p.curToken.Literal)
		p.panicModeRecovery()
		return nil
	case token.ELSE, token.ELSE_IF:
		p.errorAt(p.curToken, "'%s' has no matching 'check if' (a check can have only one 'otherwise', and it must come last)", p.curToken.Literal)
		p.panicModeRecovery()
		return nil
	case token.ON_ERROR:
		p.errorAt(p.curToken, "'on error' has no matching 'try'")
		p.panicModeRecovery()
		return nil
	case token.END_CHECK, token.END_REPEAT, token.END_DEFINE, token.END_EACH, token.END_TRY, token.END_BLOCK:
		p.errorAt(p.curToken, "'%s' has no matching block to close", p.curToken.Literal)
		p.panicModeRecovery()
		return nil
	case token.DELIMITER:
		return nil
	default:
		p.errorAt(p.curToken, "I don't understand %s at the start of a statement", describe(p.curToken))
		p.panicModeRecovery()
		return nil
	}
}

func (p *Parser) endStatement() bool {
	if p.peekToken.Type == token.DELIMITER || p.peekToken.Type == token.EOF {
		p.nextToken()
		return true
	}
	p.errorAt(p.peekToken, "unexpected %s at the end of a statement (did you forget a '.'?)", describe(p.peekToken))
	p.panicModeRecovery()
	return false
}

func (p *Parser) expectName(what, after string) bool {
	if p.expectPeek(token.IDENT) {
		return true
	}
	if token.IsKeyword(p.peekToken.Literal) {
		p.errorAt(p.peekToken, "'%s' is a reserved word and can't be used as %s", p.peekToken.Literal, what)
	} else {
		p.errorAt(p.peekToken, "expected %s after '%s' but found %s", what, after, describe(p.peekToken))
	}
	return false
}

func (p *Parser) peekIsWord(word string) bool {
	return p.peekToken.Type == token.IDENT && strings.EqualFold(p.peekToken.Literal, word)
}

func (p *Parser) peekIsWith() bool {
	return p.peekIsWord("with")
}

func (p *Parser) parseVarDeclaration() ast.Statement {
	stmt := &ast.VarDeclarationNode{Token: p.curToken}

	if !p.expectName("a variable name", stmt.Token.Literal) {
		p.panicModeRecovery()
		return nil
	}
	stmt.Name = p.curToken.Literal

	if p.peekToken.Type == token.ASSIGN {
		p.nextToken()
		p.nextToken()
		stmt.Value = p.parseExpression(precLowest)
		if stmt.Value == nil {
			p.panicModeRecovery()
			return nil
		}
	}

	if !p.endStatement() {
		return nil
	}
	return stmt
}

func (p *Parser) parseAssignment() ast.Statement {
	stmt := &ast.AssignStatement{Token: p.curToken, Name: p.curToken.Literal}
	p.nextToken()
	p.nextToken()

	stmt.Value = p.parseExpression(precLowest)
	if stmt.Value == nil {
		p.panicModeRecovery()
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	return stmt
}

func (p *Parser) parseIndexAssignment() ast.Statement {
	startTok := p.curToken
	var target ast.Expression = p.parseIdentifier()
	var lastIndex ast.Expression

	for p.peekToken.Type == token.LBRACKET {
		p.nextToken()
		open := p.curToken
		p.nextToken()
		idx := p.parseExpression(precLowest)
		if idx == nil {
			p.panicModeRecovery()
			return nil
		}
		if !p.expectPeek(token.RBRACKET) {
			p.errorAt(open, "this '[' is never closed; expected ']' but found %s", describe(p.peekToken))
			p.panicModeRecovery()
			return nil
		}
		if p.peekToken.Type == token.LBRACKET {
			target = &ast.IndexExpression{Token: open, Left: target, Index: idx}
		} else {
			lastIndex = idx
			break
		}
	}

	if p.peekToken.Type != token.ASSIGN {
		p.errorAt(p.peekToken, "expected 'is now' or 'set to' after index assignment target but found %s", describe(p.peekToken))
		p.panicModeRecovery()
		return nil
	}
	p.nextToken()
	p.nextToken()

	val := p.parseExpression(precLowest)
	if val == nil {
		p.panicModeRecovery()
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	return &ast.IndexAssignStatement{Token: startTok, Target: target, Index: lastIndex, Value: val}
}

func (p *Parser) parseShow() ast.Statement {
	stmt := &ast.ShowStatement{Token: p.curToken}
	p.nextToken()

	stmt.Value = p.parseExpression(precLowest)
	if stmt.Value == nil {
		p.panicModeRecovery()
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	return stmt
}

func (p *Parser) parseRaise() ast.Statement {
	stmt := &ast.RaiseStatement{Token: p.curToken}
	p.nextToken()

	stmt.Value = p.parseExpression(precLowest)
	if stmt.Value == nil {
		p.panicModeRecovery()
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	return stmt
}

func (p *Parser) parseTry() ast.Statement {
	stmt := &ast.TryStatement{Token: p.curToken}
	if !p.endStatement() {
		return nil
	}
	p.nextToken()

	body, ok := p.parseBlock(stmt.Token, token.ON_ERROR)
	if !ok {
		return nil
	}
	if p.curToken.Type != token.ON_ERROR {
		p.errorAt(p.curToken, "expected 'on error' after 'try' block from line %d, but found '%s'", stmt.Token.Line, p.curToken.Literal)
		return nil
	}
	stmt.Body = body

	opener := p.curToken
	if p.peekIsWord("as") {
		p.nextToken()
		if !p.expectName("an error variable name", "as") {
			p.panicModeRecovery()
			return nil
		}
		stmt.ErrorName = p.curToken.Literal
	}
	if !p.endStatement() {
		return nil
	}
	p.nextToken()

	handler, ok := p.parseBlock(opener, token.END_TRY)
	if !ok {
		return nil
	}
	stmt.Handler = handler

	if !p.endStatement() {
		return nil
	}
	return stmt
}

func (p *Parser) parseUse() ast.Statement {
	stmt := &ast.UseStatement{Token: p.curToken}
	misplaced := p.blockDepth > 0

	if !p.expectPeek(token.STRING) {
		p.errorAt(p.peekToken, "expected a module name or file path in quotes after 'use' but found %s", describe(p.peekToken))
		p.panicModeRecovery()
		return nil
	}
	stmt.Path = p.curToken.Literal

	if p.peekIsWord("as") {
		p.nextToken()
		if !p.expectName("a module alias", "as") {
			p.panicModeRecovery()
			return nil
		}
		stmt.Alias = p.curToken.Literal
	}

	if !p.endStatement() {
		return nil
	}
	if misplaced {
		p.errorAt(stmt.Token, "'use' can only be used at the top level of a program")
		return nil
	}
	return stmt
}

func (p *Parser) parseForEach() ast.Statement {
	stmt := &ast.ForEachStatement{Token: p.curToken}

	if !p.expectName("a variable name", stmt.Token.Literal) {
		p.panicModeRecovery()
		return nil
	}
	stmt.ItemName = p.curToken.Literal

	if !p.peekIsWord("in") {
		p.errorAt(p.peekToken, "expected 'in' after '%s' in 'for each' but found %s", stmt.ItemName, describe(p.peekToken))
		p.panicModeRecovery()
		return nil
	}
	p.nextToken()
	p.nextToken()

	stmt.Collection = p.parseExpression(precLowest)
	if stmt.Collection == nil {
		p.panicModeRecovery()
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	p.nextToken()

	body, ok := p.parseBlock(stmt.Token, token.END_EACH)
	if !ok {
		return nil
	}
	stmt.Body = body

	if !p.endStatement() {
		return nil
	}
	return stmt
}

func (p *Parser) parseFunctionDefinition() ast.Statement {
	stmt := &ast.FunctionDefinition{Token: p.curToken}
	misplaced := p.blockDepth > 0

	if !p.expectName("a function name", stmt.Token.Literal) {
		p.panicModeRecovery()
		return nil
	}
	stmt.Name = p.curToken.Literal

	if p.peekIsWith() {
		p.nextToken()
		for {
			if !p.expectName("a parameter name", "with") {
				p.panicModeRecovery()
				return nil
			}
			name := p.curToken.Literal
			for _, existing := range stmt.Params {
				if existing == name {
					p.errorAt(p.curToken, "the parameter '%s' appears twice in '%s'", name, stmt.Name)
				}
			}
			stmt.Params = append(stmt.Params, name)
			if p.peekToken.Type != token.AND {
				break
			}
			p.nextToken()
		}
	}

	if !p.endStatement() {
		return nil
	}
	p.nextToken()

	p.funcDepth++
	body, ok := p.parseBlock(stmt.Token, token.END_DEFINE)
	p.funcDepth--
	if !ok {
		return nil
	}
	stmt.Body = body

	if !p.endStatement() {
		return nil
	}
	if misplaced {
		p.errorAt(stmt.Token, "functions can only be defined at the top level of a program, not inside a block or another function")
		return nil
	}
	return stmt
}

func (p *Parser) parseGiveBack() ast.Statement {
	stmt := &ast.GiveBackStatement{Token: p.curToken}
	misplaced := p.funcDepth == 0

	if p.peekToken.Type != token.DELIMITER && p.peekToken.Type != token.EOF {
		p.nextToken()
		stmt.Value = p.parseExpression(precLowest)
		if stmt.Value == nil {
			p.panicModeRecovery()
			return nil
		}
	}
	if !p.endStatement() {
		return nil
	}
	if misplaced {
		p.errorAt(stmt.Token, "'give back' can only be used inside a function (define ... end define)")
		return nil
	}
	return stmt
}

func (p *Parser) parseCallStatement() ast.Statement {
	tok := p.curToken
	expr := p.parseExpression(precLowest)
	if expr == nil {
		p.panicModeRecovery()
		return nil
	}
	call, ok := expr.(*ast.CallExpression)
	if !ok {
		p.errorAt(tok, "only the call itself can be a statement; to use its result, put it in 'show' or a variable")
		p.panicModeRecovery()
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	return &ast.ExpressionStatement{Token: tok, Expression: call}
}

func (p *Parser) parseLoopBlock() ast.Statement {
	stmt := &ast.LoopBlockNode{Token: p.curToken, Until: p.curToken.Type == token.LOOP_UNTIL}
	p.nextToken()

	stmt.Condition = p.parseExpression(precLowest)
	if stmt.Condition == nil {
		p.panicModeRecovery()
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	p.nextToken()

	body, ok := p.parseBlock(stmt.Token, token.END_REPEAT)
	if !ok {
		return nil
	}
	stmt.Body = body

	if !p.endStatement() {
		return nil
	}
	return stmt
}

func (p *Parser) parseIfCondition() ast.Statement {
	chain := p.parseIfChain()
	if chain == nil {
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	return chain
}

func (p *Parser) parseIfChain() *ast.IfConditionNode {
	stmt := &ast.IfConditionNode{Token: p.curToken}
	p.nextToken()

	stmt.Condition = p.parseExpression(precLowest)
	if stmt.Condition == nil {
		p.panicModeRecovery()
		return nil
	}
	if !p.endStatement() {
		return nil
	}
	p.nextToken()

	body, ok := p.parseBlock(stmt.Token, token.END_CHECK, token.ELSE, token.ELSE_IF)
	if !ok {
		return nil
	}
	stmt.Consequent = body

	switch p.curToken.Type {
	case token.ELSE:
		opener := p.curToken
		if !p.endStatement() {
			return nil
		}
		p.nextToken()
		alt, ok := p.parseBlock(opener, token.END_CHECK)
		if !ok {
			return nil
		}
		stmt.Alternative = alt
	case token.ELSE_IF:
		nested := p.parseIfChain()
		if nested == nil {
			return nil
		}
		stmt.Alternative = []ast.Statement{nested}
	}
	return stmt
}

func (p *Parser) parseBlock(opener token.Token, closer token.Type, extra ...token.Type) ([]ast.Statement, bool) {
	body := []ast.Statement{}
	if !p.enter() {
		return body, false
	}
	defer p.leave()
	p.blockDepth++
	defer func() { p.blockDepth-- }()

	for {
		t := p.curToken.Type
		switch {
		case t == token.EOF:
			if len(p.Errors) == 0 {
				p.Incomplete = true
			}
			p.errorAt(opener, "the '%s' block opened here is never closed; finish it with '%s.'", opener.Literal, closerText(closer))
			return body, false
		case t == closer || (t == token.END_BLOCK && closer != token.ON_ERROR) || contains(extra, t):
			return body, true
		case t == token.END_CHECK || t == token.END_REPEAT || t == token.END_DEFINE || t == token.END_EACH || t == token.END_TRY || t == token.END_BLOCK:
			p.errorAt(p.curToken, "expected '%s' to close the '%s' block from line %d, but found '%s'",
				closerText(closer), opener.Literal, opener.Line, p.curToken.Literal)
			return body, false
		}
		if len(p.Errors) > maxErrors {
			return body, false
		}
		s := p.parseStatement()
		if s != nil {
			body = append(body, s)
		} else if isCloser(p.curToken.Type) {
			continue
		}
		p.nextToken()
	}
}

func isCloser(t token.Type) bool {
	return t == token.END_CHECK || t == token.END_REPEAT || t == token.END_DEFINE || t == token.END_EACH || t == token.END_TRY || t == token.END_BLOCK
}

func contains(list []token.Type, t token.Type) bool {
	for _, x := range list {
		if x == t {
			return true
		}
	}
	return false
}

func (p *Parser) parseExpression(precedence int) ast.Expression {
	if !p.enter() {
		return nil
	}
	defer p.leave()

	prefix := p.prefixParseFns[p.curToken.Type]
	if prefix == nil {
		p.errorAt(p.curToken, "expected a value or a variable but found %s", describe(p.curToken))
		return nil
	}
	leftExp := prefix()
	if leftExp == nil {
		return nil
	}

	for p.peekToken.Type != token.DELIMITER && precedence < p.peekPrecedence() {
		infix := p.infixParseFns[p.peekToken.Type]
		if infix == nil {
			return leftExp
		}
		p.nextToken()
		leftExp = infix(leftExp)
		if leftExp == nil {
			return nil
		}
	}

	return leftExp
}

func (p *Parser) parseIdentifier() ast.Expression {
	return &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
}

func (p *Parser) parseIntegerLiteral() ast.Expression {
	lit := &ast.IntegerLiteral{Token: p.curToken}
	value, err := strconv.ParseInt(p.curToken.Literal, 10, 64)
	if err != nil {
		p.errorAt(p.curToken, "the number %s is too large", p.curToken.Literal)
		return nil
	}
	lit.Value = value
	return lit
}

func (p *Parser) parseFloatLiteral() ast.Expression {
	lit := &ast.FloatLiteral{Token: p.curToken}
	value, err := strconv.ParseFloat(p.curToken.Literal, 64)
	if err != nil {
		p.errorAt(p.curToken, "the number %s is too large", p.curToken.Literal)
		return nil
	}
	lit.Value = value
	return lit
}

func (p *Parser) parseStringLiteral() ast.Expression {
	return &ast.StringLiteral{Token: p.curToken, Value: p.curToken.Literal}
}

func (p *Parser) parseBooleanLiteral() ast.Expression {
	return &ast.BooleanLiteral{Token: p.curToken, Value: p.curToken.Type == token.TRUE}
}

func (p *Parser) parseNothingLiteral() ast.Expression {
	return &ast.NothingLiteral{Token: p.curToken}
}

func (p *Parser) parsePrefixExpression() ast.Expression {
	expr := &ast.PrefixExpression{Token: p.curToken}
	prec := precPrefix
	if p.curToken.Type == token.NOT {
		expr.Operator = "not"
		prec = precNot
	} else {
		expr.Operator = "-"
	}
	p.nextToken()
	expr.Right = p.parseExpression(prec)
	if expr.Right == nil {
		return nil
	}
	return expr
}

func (p *Parser) parseAskExpression() ast.Expression {
	expr := &ast.AskExpression{Token: p.curToken}
	p.nextToken()
	expr.Prompt = p.parseExpression(precPrefix)
	if expr.Prompt == nil {
		return nil
	}
	return expr
}

func (p *Parser) parseGroupedExpression() ast.Expression {
	open := p.curToken
	p.nextToken()
	exp := p.parseExpression(precLowest)
	if exp == nil {
		return nil
	}
	if !p.expectPeek(token.RPAREN) {
		p.errorAt(open, "this '(' is never closed; expected ')' but found %s", describe(p.peekToken))
		return nil
	}
	return exp
}

func (p *Parser) parseListLiteral() ast.Expression {
	open := p.curToken
	lit := &ast.ListLiteral{Token: open, Elements: []ast.Expression{}}

	p.skipPeekNewlines()
	if p.peekToken.Type == token.RBRACKET {
		p.nextToken()
		return lit
	}

	for {
		p.skipPeekNewlines()
		p.nextToken()
		el := p.parseExpression(precLowest)
		if el == nil {
			return nil
		}
		lit.Elements = append(lit.Elements, el)

		p.skipPeekNewlines()
		if p.peekToken.Type == token.COMMA {
			p.nextToken()
			p.skipPeekNewlines()
			if p.peekToken.Type == token.RBRACKET {
				p.nextToken()
				return lit
			}
			continue
		}
		if p.peekToken.Type == token.RBRACKET {
			p.nextToken()
			return lit
		}
		p.errorAt(open, "this '[' is never closed; expected ',' or ']' but found %s", describe(p.peekToken))
		return nil
	}
}

func (p *Parser) parseMapLiteral() ast.Expression {
	open := p.curToken
	lit := &ast.MapLiteral{Token: open}

	p.skipPeekNewlines()
	if p.peekToken.Type == token.RBRACE {
		p.nextToken()
		return lit
	}

	for {
		p.skipPeekNewlines()
		p.nextToken()
		key := p.parseExpression(precLowest)
		if key == nil {
			return nil
		}
		if !p.expectPeek(token.COLON) {
			p.errorAt(p.peekToken, "expected ':' after map key but found %s", describe(p.peekToken))
			return nil
		}
		p.nextToken()
		val := p.parseExpression(precLowest)
		if val == nil {
			return nil
		}
		lit.Keys = append(lit.Keys, key)
		lit.Values = append(lit.Values, val)

		p.skipPeekNewlines()
		if p.peekToken.Type == token.COMMA {
			p.nextToken()
			p.skipPeekNewlines()
			if p.peekToken.Type == token.RBRACE {
				p.nextToken()
				return lit
			}
			continue
		}
		if p.peekToken.Type == token.RBRACE {
			p.nextToken()
			return lit
		}
		p.errorAt(open, "this '{' is never closed; expected ',' or '}' but found %s", describe(p.peekToken))
		return nil
	}
}

func (p *Parser) parseIndexExpression(left ast.Expression) ast.Expression {
	open := p.curToken
	p.nextToken()
	idx := p.parseExpression(precLowest)
	if idx == nil {
		return nil
	}
	if !p.expectPeek(token.RBRACKET) {
		p.errorAt(open, "this '[' is never closed; expected ']' but found %s", describe(p.peekToken))
		return nil
	}
	return &ast.IndexExpression{Token: open, Left: left, Index: idx}
}

func (p *Parser) parseCallExpression() ast.Expression {
	call := &ast.CallExpression{Token: p.curToken}
	if !p.expectName("a function name", "call") {
		return nil
	}
	call.Name = p.curToken.Literal

	if p.peekToken.Type == token.DOT {
		p.nextToken()
		if !p.expectName("a function name", call.Name+".") {
			return nil
		}
		call.Name = call.Name + "." + p.curToken.Literal
	}

	if p.peekIsWith() {
		p.nextToken()
		for {
			p.nextToken()
			arg := p.parseExpression(precAnd)
			if arg == nil {
				return nil
			}
			call.Arguments = append(call.Arguments, arg)
			if p.peekToken.Type != token.AND {
				break
			}
			p.nextToken()
		}
	}
	return call
}

func (p *Parser) parseInfixExpression(left ast.Expression) ast.Expression {
	expression := &ast.InfixExpression{
		Token:    p.curToken,
		Operator: operators[p.curToken.Type],
		Left:     left,
	}

	precedence := p.curPrecedence()
	p.nextToken()
	expression.Right = p.parseExpression(precedence)
	if expression.Right == nil {
		return nil
	}

	return expression
}

func (p *Parser) peekPrecedence() int {
	if prec, ok := precedences[p.peekToken.Type]; ok {
		return prec
	}
	return precLowest
}

func (p *Parser) curPrecedence() int {
	if prec, ok := precedences[p.curToken.Type]; ok {
		return prec
	}
	return precLowest
}

func (p *Parser) expectPeek(t token.Type) bool {
	if p.peekToken.Type == t {
		p.nextToken()
		return true
	}
	return false
}

func (p *Parser) panicModeRecovery() {
	for p.curToken.Type != token.DELIMITER && p.curToken.Type != token.EOF {
		p.nextToken()
	}
}
