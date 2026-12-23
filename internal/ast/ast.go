package ast

import (
	"bytes"

	"github.com/sabtain05/engo/internal/token"
)

type Node interface {
	TokenLiteral() string
	String() string
}

type Statement interface {
	Node
	statementNode()
}

type Expression interface {
	Node
	expressionNode()
}

type Program struct {
	Statements []Statement
}

func (p *Program) TokenLiteral() string {
	if len(p.Statements) > 0 {
		return p.Statements[0].TokenLiteral()
	}
	return ""
}

func (p *Program) String() string {
	var out bytes.Buffer
	for _, s := range p.Statements {
		if s != nil {
			out.WriteString(s.String())
		}
	}
	return out.String()
}

type VarDeclarationNode struct {
	Token token.Token
	Name  string
	Value Expression
}

func (v *VarDeclarationNode) statementNode()       {}
func (v *VarDeclarationNode) TokenLiteral() string { return v.Token.Literal }
func (v *VarDeclarationNode) String() string {
	var out bytes.Buffer
	out.WriteString(v.TokenLiteral())
	out.WriteByte(' ')
	out.WriteString(v.Name)
	if v.Value != nil {
		out.WriteString(" set to ")
		out.WriteString(v.Value.String())
	}
	out.WriteString(".")
	return out.String()
}

type AssignStatement struct {
	Token token.Token
	Name  string
	Value Expression
}

func (a *AssignStatement) statementNode()       {}
func (a *AssignStatement) TokenLiteral() string { return a.Token.Literal }
func (a *AssignStatement) String() string {
	return a.Name + " is now " + a.Value.String() + "."
}

type IndexAssignStatement struct {
	Token  token.Token
	Target Expression
	Index  Expression
	Value  Expression
}

func (ia *IndexAssignStatement) statementNode()       {}
func (ia *IndexAssignStatement) TokenLiteral() string { return ia.Token.Literal }
func (ia *IndexAssignStatement) String() string {
	return ia.Target.String() + "[" + ia.Index.String() + "] is now " + ia.Value.String() + "."
}

type ShowStatement struct {
	Token token.Token
	Value Expression
}

func (s *ShowStatement) statementNode()       {}
func (s *ShowStatement) TokenLiteral() string { return s.Token.Literal }
func (s *ShowStatement) String() string {
	return "show " + s.Value.String() + "."
}

type LoopBlockNode struct {
	Token     token.Token
	Until     bool
	Condition Expression
	Body      []Statement
}

func (l *LoopBlockNode) statementNode()       {}
func (l *LoopBlockNode) TokenLiteral() string { return l.Token.Literal }
func (l *LoopBlockNode) String() string {
	var out bytes.Buffer
	out.WriteString(l.TokenLiteral())
	out.WriteString(" (")
	out.WriteString(l.Condition.String())
	out.WriteString(") { ")
	writeStatements(&out, l.Body)
	out.WriteString(" }")
	return out.String()
}

type ForEachStatement struct {
	Token      token.Token
	ItemName   string
	Collection Expression
	Body       []Statement
}

func (fe *ForEachStatement) statementNode()       {}
func (fe *ForEachStatement) TokenLiteral() string { return fe.Token.Literal }
func (fe *ForEachStatement) String() string {
	var out bytes.Buffer
	out.WriteString("for each ")
	out.WriteString(fe.ItemName)
	out.WriteString(" in ")
	out.WriteString(fe.Collection.String())
	out.WriteString(" { ")
	writeStatements(&out, fe.Body)
	out.WriteString(" }")
	return out.String()
}

type TryStatement struct {
	Token     token.Token
	Body      []Statement
	ErrorName string
	Handler   []Statement
}

func (ts *TryStatement) statementNode()       {}
func (ts *TryStatement) TokenLiteral() string { return ts.Token.Literal }
func (ts *TryStatement) String() string {
	var out bytes.Buffer
	out.WriteString("try { ")
	writeStatements(&out, ts.Body)
	out.WriteString(" } on error")
	if ts.ErrorName != "" {
		out.WriteString(" as ")
		out.WriteString(ts.ErrorName)
	}
	out.WriteString(" { ")
	writeStatements(&out, ts.Handler)
	out.WriteString(" }")
	return out.String()
}

type RaiseStatement struct {
	Token token.Token
	Value Expression
}

func (rs *RaiseStatement) statementNode()       {}
func (rs *RaiseStatement) TokenLiteral() string { return rs.Token.Literal }
func (rs *RaiseStatement) String() string {
	return "raise " + rs.Value.String() + "."
}

type UseStatement struct {
	Token token.Token
	Path  string
	Alias string
}

func (u *UseStatement) statementNode()       {}
func (u *UseStatement) TokenLiteral() string { return u.Token.Literal }
func (u *UseStatement) String() string {
	if u.Alias != "" {
		return "use \"" + u.Path + "\" as " + u.Alias + "."
	}
	return "use \"" + u.Path + "\"."
}

type IfConditionNode struct {
	Token       token.Token
	Condition   Expression
	Consequent  []Statement
	Alternative []Statement
}

func (i *IfConditionNode) statementNode()       {}
func (i *IfConditionNode) TokenLiteral() string { return i.Token.Literal }
func (i *IfConditionNode) String() string {
	var out bytes.Buffer
	out.WriteString(i.TokenLiteral())
	out.WriteString(" (")
	out.WriteString(i.Condition.String())
	out.WriteString(") then { ")
	writeStatements(&out, i.Consequent)
	out.WriteString(" }")
	if len(i.Alternative) > 0 {
		out.WriteString(" otherwise { ")
		writeStatements(&out, i.Alternative)
		out.WriteString(" }")
	}
	return out.String()
}

func writeStatements(out *bytes.Buffer, stmts []Statement) {
	for _, s := range stmts {
		if s != nil {
			out.WriteString(s.String())
		}
	}
}

type FunctionDefinition struct {
	Token  token.Token
	Name   string
	Params []string
	Body   []Statement
}

func (f *FunctionDefinition) statementNode()       {}
func (f *FunctionDefinition) TokenLiteral() string { return f.Token.Literal }
func (f *FunctionDefinition) String() string {
	var out bytes.Buffer
	out.WriteString("define ")
	out.WriteString(f.Name)
	for i, p := range f.Params {
		if i == 0 {
			out.WriteString(" with ")
		} else {
			out.WriteString(" and ")
		}
		out.WriteString(p)
	}
	out.WriteString(" { ")
	writeStatements(&out, f.Body)
	out.WriteString(" }")
	return out.String()
}

type GiveBackStatement struct {
	Token token.Token
	Value Expression
}

func (g *GiveBackStatement) statementNode()       {}
func (g *GiveBackStatement) TokenLiteral() string { return g.Token.Literal }
func (g *GiveBackStatement) String() string {
	if g.Value == nil {
		return "give back."
	}
	return "give back " + g.Value.String() + "."
}

type ExpressionStatement struct {
	Token      token.Token
	Expression Expression
}

func (e *ExpressionStatement) statementNode()       {}
func (e *ExpressionStatement) TokenLiteral() string { return e.Token.Literal }
func (e *ExpressionStatement) String() string       { return e.Expression.String() + "." }

type CallExpression struct {
	Token     token.Token
	Name      string
	Arguments []Expression
}

func (c *CallExpression) expressionNode()      {}
func (c *CallExpression) TokenLiteral() string { return c.Token.Literal }
func (c *CallExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(call ")
	out.WriteString(c.Name)
	for i, a := range c.Arguments {
		if i == 0 {
			out.WriteString(" with ")
		} else {
			out.WriteString(", ")
		}
		out.WriteString(a.String())
	}
	out.WriteString(")")
	return out.String()
}

type ListLiteral struct {
	Token    token.Token
	Elements []Expression
}

func (l *ListLiteral) expressionNode()      {}
func (l *ListLiteral) TokenLiteral() string { return l.Token.Literal }
func (l *ListLiteral) String() string {
	var out bytes.Buffer
	out.WriteByte('[')
	for i, el := range l.Elements {
		if i > 0 {
			out.WriteString(", ")
		}
		out.WriteString(el.String())
	}
	out.WriteByte(']')
	return out.String()
}

type MapLiteral struct {
	Token  token.Token
	Keys   []Expression
	Values []Expression
}

func (m *MapLiteral) expressionNode()      {}
func (m *MapLiteral) TokenLiteral() string { return m.Token.Literal }
func (m *MapLiteral) String() string {
	var out bytes.Buffer
	out.WriteByte('{')
	for i := range m.Keys {
		if i > 0 {
			out.WriteString(", ")
		}
		out.WriteString(m.Keys[i].String())
		out.WriteString(": ")
		out.WriteString(m.Values[i].String())
	}
	out.WriteByte('}')
	return out.String()
}

type IndexExpression struct {
	Token token.Token
	Left  Expression
	Index Expression
}

func (ie *IndexExpression) expressionNode()      {}
func (ie *IndexExpression) TokenLiteral() string { return ie.Token.Literal }
func (ie *IndexExpression) String() string {
	return "(" + ie.Left.String() + "[" + ie.Index.String() + "])"
}

type AskExpression struct {
	Token  token.Token
	Prompt Expression
}

func (ae *AskExpression) expressionNode()      {}
func (ae *AskExpression) TokenLiteral() string { return ae.Token.Literal }
func (ae *AskExpression) String() string {
	return "(ask " + ae.Prompt.String() + ")"
}

type Identifier struct {
	Token token.Token
	Value string
}

func (i *Identifier) expressionNode()      {}
func (i *Identifier) TokenLiteral() string { return i.Token.Literal }
func (i *Identifier) String() string       { return i.Value }

type IntegerLiteral struct {
	Token token.Token
	Value int64
}

func (il *IntegerLiteral) expressionNode()      {}
func (il *IntegerLiteral) TokenLiteral() string { return il.Token.Literal }
func (il *IntegerLiteral) String() string       { return il.Token.Literal }

type FloatLiteral struct {
	Token token.Token
	Value float64
}

func (fl *FloatLiteral) expressionNode()      {}
func (fl *FloatLiteral) TokenLiteral() string { return fl.Token.Literal }
func (fl *FloatLiteral) String() string       { return fl.Token.Literal }

type StringLiteral struct {
	Token token.Token
	Value string
}

func (sl *StringLiteral) expressionNode()      {}
func (sl *StringLiteral) TokenLiteral() string { return sl.Token.Literal }
func (sl *StringLiteral) String() string       { return "\"" + sl.Value + "\"" }

type BooleanLiteral struct {
	Token token.Token
	Value bool
}

func (b *BooleanLiteral) expressionNode()      {}
func (b *BooleanLiteral) TokenLiteral() string { return b.Token.Literal }
func (b *BooleanLiteral) String() string       { return b.Token.Literal }

type NothingLiteral struct {
	Token token.Token
}

func (n *NothingLiteral) expressionNode()      {}
func (n *NothingLiteral) TokenLiteral() string { return n.Token.Literal }
func (n *NothingLiteral) String() string       { return "nothing" }

type PrefixExpression struct {
	Token    token.Token
	Operator string
	Right    Expression
}

func (pe *PrefixExpression) expressionNode()      {}
func (pe *PrefixExpression) TokenLiteral() string { return pe.Token.Literal }
func (pe *PrefixExpression) String() string {
	if pe.Operator == "-" {
		return "(-" + pe.Right.String() + ")"
	}
	return "(" + pe.Operator + " " + pe.Right.String() + ")"
}

type InfixExpression struct {
	Token    token.Token
	Left     Expression
	Operator string
	Right    Expression
}

func (oe *InfixExpression) expressionNode()      {}
func (oe *InfixExpression) TokenLiteral() string { return oe.Token.Literal }
func (oe *InfixExpression) String() string {
	return "(" + oe.Left.String() + " " + oe.Operator + " " + oe.Right.String() + ")"
}
