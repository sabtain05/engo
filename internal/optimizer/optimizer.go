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
		if node.Operator == "-" {
			if v, ok := literalValue(node.Right); ok {
				if res, err := object.Negate(v); err == nil {
					return literalFrom(res)
				}
			}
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
				res, err = object.Arith(node.Operator, l, r)
			case "==", "!=", "<", ">", "<=", ">=":
				res, err = object.Compare(node.Operator, l, r)
			default:
				return node
			}
			if err == nil {
				return literalFrom(res)
			}
		}
		return node
	}
	return expr
}

func literalValue(e ast.Expression) (object.Object, bool) {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return &object.Integer{Value: n.Value}, true
	case *ast.FloatLiteral:
		return &object.Float{Value: n.Value}, true
	}
	return nil, false
}

func literalFrom(o object.Object) ast.Expression {
	switch v := o.(type) {
	case *object.Integer:
		return &ast.IntegerLiteral{Token: token.Token{Type: token.NUMBER, Literal: strconv.FormatInt(v.Value, 10)}, Value: v.Value}
	case *object.Float:
		return &ast.FloatLiteral{Token: token.Token{Type: token.FLOAT, Literal: v.Inspect()}, Value: v.Value}
	case *object.Boolean:
		lit := "false"
		tt := token.FALSE
		if v.Value {
			lit, tt = "true", token.TRUE
		}
		return &ast.BooleanLiteral{Token: token.Token{Type: tt, Literal: lit}, Value: v.Value}
	}
	return nil
}
