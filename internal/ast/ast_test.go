package ast

import (
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/token"
)

func tok(t token.Type, lit string) token.Token {
	return token.Token{Type: t, Literal: lit, Line: 1, Col: 1}
}

func TestEveryNodeRendersAndNamesItsToken(t *testing.T) {
	id := &Identifier{Token: tok(token.IDENT, "x"), Value: "x"}
	one := &IntegerLiteral{Token: tok(token.NUMBER, "1"), Value: 1}
	half := &FloatLiteral{Token: tok(token.FLOAT, "0.5"), Value: 0.5}
	text := &StringLiteral{Token: tok(token.STRING, "hi"), Value: "hi"}
	yes := &BooleanLiteral{Token: tok(token.TRUE, "true"), Value: true}
	none := &NothingLiteral{Token: tok(token.NOTHING, "nothing")}
	neg := &PrefixExpression{Token: tok(token.MINUS, "-"), Operator: "-", Right: one}
	not := &PrefixExpression{Token: tok(token.NOT, "not"), Operator: "not", Right: yes}
	sum := &InfixExpression{Token: tok(token.PLUS, "plus"), Left: id, Operator: "+", Right: one}
	call0 := &CallExpression{Token: tok(token.CALL, "call"), Name: "f"}
	call2 := &CallExpression{Token: tok(token.CALL, "call"), Name: "g", Arguments: []Expression{one, text}}

	exprs := []struct {
		n    Expression
		want string
		lit  string
	}{
		{id, "x", "x"}, {one, "1", "1"}, {half, "0.5", "0.5"}, {text, `"hi"`, "hi"},
		{yes, "true", "true"}, {none, "nothing", "nothing"}, {neg, "(-1)", "-"}, {not, "(not true)", "not"},
		{sum, "(x + 1)", "plus"}, {call0, "(call f)", "call"}, {call2, `(call g with 1, "hi")`, "call"},
	}
	for _, e := range exprs {
		e.n.expressionNode()
		if e.n.String() != e.want || e.n.TokenLiteral() != e.lit {
			t.Errorf("%T: String %q / TokenLiteral %q, want %q / %q", e.n, e.n.String(), e.n.TokenLiteral(), e.want, e.lit)
		}
	}

	decl := &VarDeclarationNode{Token: tok(token.CREATE_VAR, "create variable"), Name: "a", Value: one}
	declBare := &VarDeclarationNode{Token: tok(token.CREATE_VAR, "create variable"), Name: "b"}
	assign := &AssignStatement{Token: tok(token.IDENT, "a"), Name: "a", Value: sum}
	show := &ShowStatement{Token: tok(token.SHOW, "show"), Value: id}
	exprStmt := &ExpressionStatement{Token: tok(token.CALL, "call"), Expression: call0}
	giveBack := &GiveBackStatement{Token: tok(token.GIVE_BACK, "give back"), Value: one}
	giveNothing := &GiveBackStatement{Token: tok(token.GIVE_BACK, "give back")}
	ifs := &IfConditionNode{Token: tok(token.IF_CONDITION, "check if"), Condition: yes, Consequent: []Statement{show}, Alternative: []Statement{decl}}
	ifNoElse := &IfConditionNode{Token: tok(token.IF_CONDITION, "check if"), Condition: yes}
	loop := &LoopBlockNode{Token: tok(token.LOOP_START, "repeat while"), Condition: yes, Body: []Statement{show, nil}}
	def := &FunctionDefinition{Token: tok(token.DEFINE, "define"), Name: "f", Params: []string{"a", "b"}, Body: []Statement{giveBack}}
	def0 := &FunctionDefinition{Token: tok(token.DEFINE, "define"), Name: "g"}

	stmts := []struct {
		n    Statement
		want string
		lit  string
	}{
		{decl, "create variable a set to 1.", "create variable"},
		{declBare, "create variable b.", "create variable"},
		{assign, "a is now (x + 1).", "a"},
		{show, "show x.", "show"},
		{exprStmt, "(call f).", "call"},
		{giveBack, "give back 1.", "give back"},
		{giveNothing, "give back.", "give back"},
		{ifs, "check if (true) then { show x. } otherwise { create variable a set to 1. }", "check if"},
		{ifNoElse, "check if (true) then {  }", "check if"},
		{loop, "repeat while (true) { show x. }", "repeat while"},
		{def, "define f with a and b { give back 1. }", "define"},
		{def0, "define g {  }", "define"},
	}
	for _, s := range stmts {
		s.n.statementNode()
		if s.n.String() != s.want || s.n.TokenLiteral() != s.lit {
			t.Errorf("%T: String %q / TokenLiteral %q, want %q / %q", s.n, s.n.String(), s.n.TokenLiteral(), s.want, s.lit)
		}
	}

	empty := &Program{}
	if empty.TokenLiteral() != "" || empty.String() != "" {
		t.Error("empty program")
	}
	prog := &Program{Statements: []Statement{show, nil, decl}}
	if prog.TokenLiteral() != "show" || !strings.Contains(prog.String(), "show x.create variable a set to 1.") {
		t.Errorf("program: %q / %q", prog.TokenLiteral(), prog.String())
	}
}
