package eval

import (
	"fmt"
	"strings"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/object"
	"github.com/sabtain05/engo/internal/stdlib"
)

const MaxCallDepth = 10000

type ReturnValue struct{ Value object.Object }

func (r *ReturnValue) Type() object.Type { return "RETURN" }
func (r *ReturnValue) Inspect() string   { return r.Value.Inspect() }

func isReturn(obj object.Object) bool {
	_, ok := obj.(*ReturnValue)
	return ok
}

type Error struct{ Message string }

func (e *Error) Type() object.Type { return "ERROR" }
func (e *Error) Inspect() string   { return "ERROR: " + e.Message }

func newError(format string, a ...interface{}) *Error {
	return &Error{Message: fmt.Sprintf(format, a...)}
}
func IsError(obj object.Object) bool {
	_, ok := obj.(*Error)
	return ok
}

func Eval(node ast.Node, env *Environment) object.Object {
	switch node := node.(type) {
	case *ast.Program:
		root := env.Root()
		if root.functions == nil {
			root.functions = map[string]*ast.FunctionDefinition{}
		}
		for _, stmt := range node.Statements {
			if def, ok := stmt.(*ast.FunctionDefinition); ok {
				if _, _, isBuiltin := stdlib.Lookup(def.Name); isBuiltin {
					return newError("'%s' is a built-in function and cannot be redefined", def.Name)
				}
				if _, exists := root.functions[def.Name]; exists {
					return newError("a function named '%s' already exists", def.Name)
				}
				root.functions[def.Name] = def
			}
		}
		return evalStatements(node.Statements, env)

	case *ast.UseStatement:
		return object.Nothing

	case *ast.FunctionDefinition:
		return object.Nothing

	case *ast.GiveBackStatement:
		if env.Root().callDepth == 0 {
			return newError("'give back' can only be used inside a function")
		}
		if node.Value == nil {
			return &ReturnValue{Value: object.Nothing}
		}
		val := Eval(node.Value, env)
		if IsError(val) {
			return val
		}
		return &ReturnValue{Value: val}

	case *ast.RaiseStatement:
		val := Eval(node.Value, env)
		if IsError(val) {
			return val
		}
		return newError("%s", object.Display(val))

	case *ast.TryStatement:
		res := evalStatements(node.Body, NewEnclosedEnvironment(env))
		if IsError(res) {
			msg := strings.TrimPrefix(res.(*Error).Message, "runtime error: ")
			hEnv := NewEnclosedEnvironment(env)
			if node.ErrorName != "" {
				hEnv.Set(node.ErrorName, &object.String{Value: msg})
			}
			return evalStatements(node.Handler, hEnv)
		}
		return res

	case *ast.ExpressionStatement:
		val := Eval(node.Expression, env)
		if IsError(val) {
			return val
		}
		return object.Nothing

	case *ast.CallExpression:
		return evalCall(node, env)

	case *ast.VarDeclarationNode:
		if env.HasOwn(node.Name) {
			return newError("'%s' already exists", node.Name)
		}
		if node.Value == nil {
			env.Set(node.Name, nil)
			return object.Nothing
		}
		val := Eval(node.Value, env)
		if IsError(val) {
			return val
		}
		env.Set(node.Name, val)
		return val

	case *ast.AssignStatement:
		val := Eval(node.Value, env)
		if IsError(val) {
			return val
		}
		if !env.Update(node.Name, val) {
			return newError("undefined variable '%s'", node.Name)
		}
		return val

	case *ast.IndexAssignStatement:
		target := Eval(node.Target, env)
		if IsError(target) {
			return target
		}
		idx := Eval(node.Index, env)
		if IsError(idx) {
			return idx
		}
		val := Eval(node.Value, env)
		if IsError(val) {
			return val
		}
		if err := object.SetIndex(target, idx, val); err != nil {
			return newError("runtime error: %s", err)
		}
		return val

	case *ast.ShowStatement:
		val := Eval(node.Value, env)
		if IsError(val) {
			return val
		}
		fmt.Fprintln(env.Writer(), object.Display(val))
		return object.Nothing

	case *ast.ListLiteral:
		elems := make([]object.Object, len(node.Elements))
		for i, el := range node.Elements {
			v := Eval(el, env)
			if IsError(v) {
				return v
			}
			elems[i] = v
		}
		return &object.List{Elements: elems}

	case *ast.MapLiteral:
		pairs := make(map[object.MapKey]object.MapPair, len(node.Keys))
		for i := range node.Keys {
			k := Eval(node.Keys[i], env)
			if IsError(k) {
				return k
			}
			v := Eval(node.Values[i], env)
			if IsError(v) {
				return v
			}
			mk, err := object.MakeMapKey(k)
			if err != nil {
				return newError("runtime error: %s", err)
			}
			pairs[mk] = object.MapPair{Key: k, Value: v}
		}
		return &object.Map{Pairs: pairs}

	case *ast.IndexExpression:
		target := Eval(node.Left, env)
		if IsError(target) {
			return target
		}
		idx := Eval(node.Index, env)
		if IsError(idx) {
			return idx
		}
		res, err := object.Index(target, idx)
		if err != nil {
			return newError("runtime error: %s", err)
		}
		return res

	case *ast.AskExpression:
		prompt := Eval(node.Prompt, env)
		if IsError(prompt) {
			return prompt
		}
		fmt.Fprint(env.Writer(), object.Display(prompt))
		line, err := env.ReadLine()
		if err != nil {
			return newError("runtime error: could not read input: %s", err)
		}
		return &object.String{Value: line}

	case *ast.Identifier:
		val, ok := env.Get(node.Value)
		if !ok {
			return newError("undefined variable '%s'", node.Value)
		}
		if val == nil {
			return newError("'%s' has no value yet", node.Value)
		}
		return val

	case *ast.IntegerLiteral:
		return &object.Integer{Value: node.Value}
	case *ast.FloatLiteral:
		return &object.Float{Value: node.Value}
	case *ast.StringLiteral:
		return &object.String{Value: node.Value}
	case *ast.BooleanLiteral:
		return object.FromBool(node.Value)
	case *ast.NothingLiteral:
		return object.Nothing

	case *ast.PrefixExpression:
		right := Eval(node.Right, env)
		if IsError(right) {
			return right
		}
		if node.Operator == "not" {
			return object.Not(right)
		}
		res, err := object.Negate(right)
		if err != nil {
			return newError("runtime error: %s", err)
		}
		return res

	case *ast.InfixExpression:
		return evalInfix(node, env)

	case *ast.IfConditionNode:
		cond := Eval(node.Condition, env)
		if IsError(cond) {
			return cond
		}
		if object.IsTruthy(cond) {
			return evalStatements(node.Consequent, NewEnclosedEnvironment(env))
		}
		if len(node.Alternative) > 0 {
			return evalStatements(node.Alternative, NewEnclosedEnvironment(env))
		}
		return object.Nothing

	case *ast.LoopBlockNode:
		result := object.Object(object.Nothing)
		for {
			cond := Eval(node.Condition, env)
			if IsError(cond) {
				return cond
			}
			if object.IsTruthy(cond) == node.Until {
				break
			}
			result = evalStatements(node.Body, NewEnclosedEnvironment(env))
			if IsError(result) || isReturn(result) {
				return result
			}
		}
		return result

	case *ast.ForEachStatement:
		col := Eval(node.Collection, env)
		if IsError(col) {
			return col
		}
		items, err := object.IterableItems(col)
		if err != nil {
			return newError("runtime error: %s", err)
		}
		result := object.Object(object.Nothing)
		for _, item := range items {
			iterEnv := NewEnclosedEnvironment(env)
			iterEnv.Set(node.ItemName, item)
			result = evalStatements(node.Body, iterEnv)
			if IsError(result) || isReturn(result) {
				return result
			}
		}
		return result
	}
	return newError("cannot evaluate %T", node)
}

func evalStatements(stmts []ast.Statement, env *Environment) object.Object {
	var result object.Object = object.Nothing
	for _, stmt := range stmts {
		if stmt == nil {
			continue
		}
		result = Eval(stmt, env)
		if IsError(result) || isReturn(result) {
			return result
		}
	}
	return result
}

func evalCall(node *ast.CallExpression, env *Environment) object.Object {
	root := env.Root()
	if def, ok := root.functions[node.Name]; ok {
		if len(node.Arguments) != len(def.Params) {
			return newError("'%s' takes %d values but was given %d", node.Name, len(def.Params), len(node.Arguments))
		}
		args := make([]object.Object, len(node.Arguments))
		for i, a := range node.Arguments {
			v := Eval(a, env)
			if IsError(v) {
				return v
			}
			args[i] = v
		}

		if root.callDepth >= MaxCallDepth {
			return newError("runtime error: too many nested calls (limit %d)", MaxCallDepth)
		}
		root.callDepth++
		defer func() { root.callDepth-- }()
		fnEnv := NewEnclosedEnvironment(root)
		for i, p := range def.Params {
			fnEnv.Set(p, args[i])
		}
		result := evalStatements(def.Body, fnEnv)
		if IsError(result) {
			return result
		}
		if rv, ok := result.(*ReturnValue); ok {
			return rv.Value
		}
		return object.Nothing
	}

	if b, _, ok := stdlib.Lookup(node.Name); ok {
		if len(node.Arguments) != len(b.Params) {
			return newError("'%s' takes %d values but was given %d", node.Name, len(b.Params), len(node.Arguments))
		}
		args := make([]object.Object, len(node.Arguments))
		for i, a := range node.Arguments {
			v := Eval(a, env)
			if IsError(v) {
				return v
			}
			args[i] = v
		}
		if b.Name == "sys.read_line" {
			line, err := env.ReadLine()
			if err != nil {
				return newError("runtime error: could not read input: %s", err)
			}
			return &object.String{Value: line}
		}
		res, err := b.Fn(args...)
		if err != nil {
			return newError("runtime error: %s", err)
		}
		return res
	}

	return newError("undefined function '%s'", node.Name)
}

func evalInfix(node *ast.InfixExpression, env *Environment) object.Object {
	left := Eval(node.Left, env)
	if IsError(left) {
		return left
	}
	switch node.Operator {
	case "and":
		if !object.IsTruthy(left) {
			return object.False
		}
		right := Eval(node.Right, env)
		if IsError(right) {
			return right
		}
		return object.FromBool(object.IsTruthy(right))
	case "or":
		if object.IsTruthy(left) {
			return object.True
		}
		right := Eval(node.Right, env)
		if IsError(right) {
			return right
		}
		return object.FromBool(object.IsTruthy(right))
	}

	right := Eval(node.Right, env)
	if IsError(right) {
		return right
	}

	var (
		res object.Object
		err error
	)
	switch node.Operator {
	case "+", "-", "*", "/", "%":
		res, err = object.Arith(node.Operator, left, right)
	default:
		res, err = object.Compare(node.Operator, left, right)
	}
	if err != nil {
		return newError("runtime error: %s", err)
	}
	return res
}
