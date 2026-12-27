package optimizer

import (
	"strconv"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/object"
	"github.com/sabtain05/engo/internal/token"
)

type Optimizer struct{}

func New() *Optimizer { return &Optimizer{} }

func (o *Optimizer) Optimize(program *ast.Program) *ast.Program {
	if program == nil {
		return nil
	}
	program.Statements = o.optimizeStatements(program.Statements)
	return program
}

func (o *Optimizer) optimizeStatements(stmts []ast.Statement) []ast.Statement {
	out := make([]ast.Statement, 0, len(stmts))
	for _, stmt := range stmts {
		if stmt != nil {
			out = append(out, o.optimizeStatement(stmt))
		}
	}
	return out
}

func (o *Optimizer) optimizeStatement(stmt ast.Statement) ast.Statement {
	switch node := stmt.(type) {
	case *ast.VarDeclarationNode:
		node.Value = o.foldExpression(node.Value)
	case *ast.AssignStatement:
		node.Value = o.foldExpression(node.Value)
	case *ast.IndexAssignStatement:
		node.Target = o.foldExpression(node.Target)
		node.Index = o.foldExpression(node.Index)
		node.Value = o.foldExpression(node.Value)
	case *ast.ShowStatement:
		node.Value = o.foldExpression(node.Value)
	case *ast.RaiseStatement:
		node.Value = o.foldExpression(node.Value)
	case *ast.ExpressionStatement:
		node.Expression = o.foldExpression(node.Expression)
	case *ast.GiveBackStatement:
		node.Value = o.foldExpression(node.Value)
	case *ast.FunctionDefinition:
		node.Body = o.optimizeStatements(node.Body)
	case *ast.LoopBlockNode:
		node.Condition = o.foldExpression(node.Condition)
		node.Body = o.optimizeStatements(node.Body)
	case *ast.ForEachStatement:
		node.Collection = o.foldExpression(node.Collection)
		node.Body = o.optimizeStatements(node.Body)
	case *ast.TryStatement:
		node.Body = o.optimizeStatements(node.Body)
		node.Handler = o.optimizeStatements(node.Handler)
	case *ast.IfConditionNode:
		node.Condition = o.foldExpression(node.Condition)
		node.Consequent = o.optimizeStatements(node.Consequent)
		node.Alternative = o.optimizeStatements(node.Alternative)
	}
	return stmt
}

func (o *Optimizer) foldExpression(expr ast.Expression) ast.Expression {
	if expr == nil {
		return nil
	}

	switch node := expr.(type) {
	case *ast.CallExpression:
		for i, arg := range node.Arguments {
			node.Arguments[i] = o.foldExpression(arg)
		}
		return node

	case *ast.ListLiteral:
		for i, el := range node.Elements {
			node.Elements[i] = o.foldExpression(el)
		}
		return node

	case *ast.MapLiteral:
		for i := range node.Keys {
			node.Keys[i] = o.foldExpression(node.Keys[i])
			node.Values[i] = o.foldExpression(node.Values[i])
		}
		return node

	case *ast.IndexExpression:
		node.Left = o.foldExpression(node.Left)
		node.Index = o.foldExpression(node.Index)
		return node

	case *ast.AskExpression:
		node.Prompt = o.foldExpression(node.Prompt)
		return node

	case *ast.PrefixExpression:
		node.Right = o.foldExpression(node.Right)
		v, ok := literalValue(node.Right)
		if !ok {
			return node
		}
		switch node.Operator {
		case "-":
			if isNumeric(v) {
				if res, err := object.Negate(v); err == nil {
					return literalFrom(res, node.Token)
				}
			}
		case "not":
			return literalFrom(object.Not(v), node.Token)
		}
		return node

	case *ast.InfixExpression:
		node.Left = o.foldExpression(node.Left)
		node.Right = o.foldExpression(node.Right)

		l, lok := literalValue(node.Left)
		r, rok := literalValue(node.Right)
		if lok && rok {
			var (
				res object.Object
				err error
			)
			switch node.Operator {
			case "+", "-", "*", "/", "%":
				if !isNumeric(l) || !isNumeric(r) {
					return node
				}
				res, err = object.Arith(node.Operator, l, r)
			case "==", "!=", "<", ">", "<=", ">=":
				res, err = object.Compare(node.Operator, l, r)
			case "and":
				res = object.FromBool(object.IsTruthy(l) && object.IsTruthy(r))
			case "or":
				res = object.FromBool(object.IsTruthy(l) || object.IsTruthy(r))
			default:
				return node
			}
			if err == nil {
				if folded := literalFrom(res, node.Token); folded != nil {
					return folded
				}
			}
		}
		return node
	}
	return expr
}

func isNumeric(o object.Object) bool {
	switch o.(type) {
	case *object.Integer, *object.Float:
		return true
	}
	return false
}

func literalValue(e ast.Expression) (object.Object, bool) {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return &object.Integer{Value: n.Value}, true
	case *ast.FloatLiteral:
		return &object.Float{Value: n.Value}, true
	case *ast.BooleanLiteral:
		return object.FromBool(n.Value), true
	case *ast.StringLiteral:
		return &object.String{Value: n.Value}, true
	case *ast.NothingLiteral:
		return object.Nothing, true
	}
	return nil, false
}

func literalFrom(o object.Object, origin token.Token) ast.Expression {
	tok := token.Token{
		Line:   origin.Line,
		Col:    origin.Col,
		Span:   origin.Span,
		Source: origin.Source,
	}
	switch v := o.(type) {
	case *object.Integer:
		tok.Type = token.NUMBER
		tok.Literal = strconv.FormatInt(v.Value, 10)
		return &ast.IntegerLiteral{Token: tok, Value: v.Value}
	case *object.Float:
		tok.Type = token.FLOAT
		tok.Literal = v.Inspect()
		return &ast.FloatLiteral{Token: tok, Value: v.Value}
	case *object.Boolean:
		if v.Value {
			tok.Type = token.TRUE
			tok.Literal = "true"
		} else {
			tok.Type = token.FALSE
			tok.Literal = "false"
		}
		return &ast.BooleanLiteral{Token: tok, Value: v.Value}
	}
	return nil
}
