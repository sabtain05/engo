package compiler

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/code"
	"github.com/sabtain05/engo/internal/object"
	"github.com/sabtain05/engo/internal/stdlib"
	"github.com/sabtain05/engo/internal/token"
)

type constKey struct {
	typ       object.Type
	intVal    int64
	floatBits uint64
	strVal    string
}

func makeConstKey(obj object.Object) (constKey, bool) {
	switch v := obj.(type) {
	case *object.Integer:
		return constKey{typ: object.INTEGER, intVal: v.Value}, true
	case *object.Float:
		return constKey{typ: object.FLOAT, floatBits: math.Float64bits(v.Value)}, true
	case *object.String:
		return constKey{typ: object.STRING, strVal: v.Value}, true
	}
	return constKey{}, false
}

type State struct {
	Symbols       *SymbolTable
	Constants     []object.Object
	constIndex    map[constKey]int
	Functions     []*code.Function
	funcIndex     map[string]int
	HostFuncs     []string
	hostFuncIndex map[string]int
	Sources       []string
	sourceIndex   map[string]int
}

func NewState() *State {
	return &State{
		Symbols:       NewSymbolTable(),
		Constants:     []object.Object{},
		constIndex:    map[constKey]int{},
		funcIndex:     map[string]int{},
		hostFuncIndex: map[string]int{},
		Sources:       []string{""},
		sourceIndex:   map[string]int{"": 0},
	}
}

func (s *State) PredefineGlobals(names []string) {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	for _, name := range sorted {
		if name == "" {
			continue
		}
		if _, ok := s.Symbols.Resolve(name); !ok {
			s.Symbols.Define(name)
		}
	}
}

func (s *State) RegisterHostFuncs(names []string) {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	for _, name := range sorted {
		if name == "" {
			continue
		}
		if _, exists := s.hostFuncIndex[name]; exists {
			continue
		}
		s.hostFuncIndex[name] = len(s.HostFuncs)
		s.HostFuncs = append(s.HostFuncs, name)
	}
}

func (s *State) Clone() *State {
	c := &State{
		Symbols:       s.Symbols.Clone(),
		Constants:     append([]object.Object(nil), s.Constants...),
		constIndex:    make(map[constKey]int, len(s.constIndex)),
		Functions:     append([]*code.Function(nil), s.Functions...),
		funcIndex:     make(map[string]int, len(s.funcIndex)),
		HostFuncs:     append([]string(nil), s.HostFuncs...),
		hostFuncIndex: make(map[string]int, len(s.hostFuncIndex)),
		Sources:       append([]string(nil), s.Sources...),
		sourceIndex:   make(map[string]int, len(s.sourceIndex)),
	}
	for k, v := range s.constIndex {
		c.constIndex[k] = v
	}
	for k, v := range s.funcIndex {
		c.funcIndex[k] = v
	}
	for k, v := range s.hostFuncIndex {
		c.hostFuncIndex[k] = v
	}
	for k, v := range s.sourceIndex {
		c.sourceIndex[k] = v
	}
	return c
}

type Compiler struct {
	state        *State
	instructions code.Instruction
	lines        code.LineTable
	sources      code.SourceMap
	curLine      int
	curSourceID  int
	symbolTable  *SymbolTable
	inFunction   bool
	err          error
}

func New() *Compiler { return NewWithState(NewState()) }

func NewWithState(state *State) *Compiler {
	return &Compiler{
		state:        state,
		instructions: code.Instruction{},
		symbolTable:  state.Symbols,
	}
}

func posErr(tok token.Token, format string, args ...interface{}) error {
	return token.NewPositionError(tok, fmt.Sprintf(format, args...), nil)
}

func (c *Compiler) Compile(node ast.Node) error {
	switch node := node.(type) {
	case *ast.Program:
		return c.compileProgram(node)

	case *ast.UseStatement:
		return nil

	case *ast.FunctionDefinition:
		return c.compileFunction(node)

	case *ast.VarDeclarationNode:
		c.setPosition(node.Token)
		if c.symbolTable.IsDeclaredInCurrentScope(node.Name) {
			return posErr(node.Token, "'%s' already exists; to change it write: %s is now <value>.", node.Name, node.Name)
		}
		if node.Value != nil {
			if err := c.Compile(node.Value); err != nil {
				return err
			}
			c.storeSymbol(c.symbolTable.Define(node.Name))
		} else {
			c.clearSymbol(c.symbolTable.Define(node.Name))
		}

	case *ast.AssignStatement:
		c.setPosition(node.Token)
		if err := c.Compile(node.Value); err != nil {
			return err
		}
		symbol, ok := c.symbolTable.Resolve(node.Name)
		if !ok {
			return posErr(node.Token, "undefined variable '%s'; create it first with: create variable %s.", node.Name, node.Name)
		}
		c.storeSymbol(symbol)

	case *ast.IndexAssignStatement:
		c.setPosition(node.Token)
		if err := c.Compile(node.Target); err != nil {
			return err
		}
		if err := c.Compile(node.Index); err != nil {
			return err
		}
		if err := c.Compile(node.Value); err != nil {
			return err
		}
		c.emit(code.OpSetIndex)

	case *ast.ShowStatement:
		c.setPosition(node.Token)
		if err := c.Compile(node.Value); err != nil {
			return err
		}
		c.emit(code.OpPrint)

	case *ast.RaiseStatement:
		c.setPosition(node.Token)
		if err := c.Compile(node.Value); err != nil {
			return err
		}
		c.emit(code.OpRaise)

	case *ast.TryStatement:
		c.setPosition(node.Token)
		pushPos := c.emit(code.OpPushHandler, 0)
		if err := c.compileBlock(node.Body); err != nil {
			return err
		}
		c.emit(code.OpPopHandler)
		jumpEnd := c.emit(code.OpJump, 0)

		catchPos := len(c.instructions)
		c.changeOperand(pushPos, catchPos)

		c.symbolTable.EnterBlock()
		if node.ErrorName != "" {
			errSym := c.symbolTable.Define(node.ErrorName)
			c.storeSymbol(errSym)
		} else {
			c.emit(code.OpPop)
		}
		for _, stmt := range node.Handler {
			if stmt != nil {
				if err := c.Compile(stmt); err != nil {
					c.symbolTable.ExitBlock()
					return err
				}
			}
		}
		c.symbolTable.ExitBlock()
		c.changeOperand(jumpEnd, len(c.instructions))

	case *ast.ExpressionStatement:
		c.setPosition(node.Token)
		if err := c.Compile(node.Expression); err != nil {
			return err
		}
		c.emit(code.OpPop)

	case *ast.GiveBackStatement:
		c.setPosition(node.Token)
		if !c.inFunction {
			return posErr(node.Token, "'give back' can only be used inside a function")
		}
		if node.Value != nil {
			if err := c.Compile(node.Value); err != nil {
				return err
			}
		} else {
			c.emit(code.OpNull)
		}
		c.emit(code.OpReturn)

	case *ast.ListLiteral:
		for _, el := range node.Elements {
			if err := c.Compile(el); err != nil {
				return err
			}
		}
		c.emit(code.OpBuildList, len(node.Elements))

	case *ast.MapLiteral:
		for i := range node.Keys {
			if err := c.Compile(node.Keys[i]); err != nil {
				return err
			}
			if err := c.Compile(node.Values[i]); err != nil {
				return err
			}
		}
		c.emit(code.OpBuildMap, len(node.Keys))

	case *ast.IndexExpression:
		if err := c.Compile(node.Left); err != nil {
			return err
		}
		if err := c.Compile(node.Index); err != nil {
			return err
		}
		c.emit(code.OpIndex)

	case *ast.AskExpression:
		if err := c.Compile(node.Prompt); err != nil {
			return err
		}
		c.emit(code.OpAsk)

	case *ast.PrefixExpression:
		if err := c.Compile(node.Right); err != nil {
			return err
		}
		switch node.Operator {
		case "-":
			c.emit(code.OpMinus)
		case "not":
			c.emit(code.OpNot)
		default:
			return posErr(node.Token, "unknown operator: %s", node.Operator)
		}

	case *ast.InfixExpression:
		return c.compileInfix(node)

	case *ast.CallExpression:
		return c.compileCall(node)

	case *ast.Identifier:
		symbol, ok := c.symbolTable.Resolve(node.Value)
		if !ok {
			if _, isFn := c.state.funcIndex[node.Value]; isFn {
				return posErr(node.Token, "'%s' is a function, not a variable; did you mean: call %s?", node.Value, node.Value)
			}
			if _, _, isBuiltin := stdlib.Lookup(node.Value); isBuiltin {
				return posErr(node.Token, "'%s' is a function, not a variable; did you mean: call %s?", node.Value, node.Value)
			}
			return posErr(node.Token, "undefined variable '%s'", node.Value)
		}
		c.loadSymbol(symbol)

	case *ast.IntegerLiteral:
		c.emit(code.OpConstant, c.addConstant(&object.Integer{Value: node.Value}))

	case *ast.FloatLiteral:
		c.emit(code.OpConstant, c.addConstant(&object.Float{Value: node.Value}))

	case *ast.StringLiteral:
		c.emit(code.OpConstant, c.addConstant(&object.String{Value: node.Value}))

	case *ast.BooleanLiteral:
		if node.Value {
			c.emit(code.OpTrue)
		} else {
			c.emit(code.OpFalse)
		}

	case *ast.NothingLiteral:
		c.emit(code.OpNull)

	case *ast.IfConditionNode:
		c.setPosition(node.Token)
		if err := c.Compile(node.Condition); err != nil {
			return err
		}
		jumpIfFalsePos := c.emit(code.OpJumpIfFalse, 0)
		if err := c.compileBlock(node.Consequent); err != nil {
			return err
		}
		if len(node.Alternative) > 0 {
			jumpOverElsePos := c.emit(code.OpJump, 0)
			c.changeOperand(jumpIfFalsePos, len(c.instructions))
			if err := c.compileBlock(node.Alternative); err != nil {
				return err
			}
			c.changeOperand(jumpOverElsePos, len(c.instructions))
		} else {
			c.changeOperand(jumpIfFalsePos, len(c.instructions))
		}

	case *ast.LoopBlockNode:
		c.setPosition(node.Token)
		startingPos := len(c.instructions)
		if err := c.Compile(node.Condition); err != nil {
			return err
		}
		if node.Until {
			c.emit(code.OpNot)
		}
		jumpIfFalsePos := c.emit(code.OpJumpIfFalse, 0)
		if err := c.compileBlock(node.Body); err != nil {
			return err
		}
		c.setPosition(node.Token)
		c.emit(code.OpJump, startingPos)
		c.changeOperand(jumpIfFalsePos, len(c.instructions))

	case *ast.ForEachStatement:
		c.setPosition(node.Token)
		if err := c.Compile(node.Collection); err != nil {
			return err
		}
		c.emit(code.OpIterInit)
		loopStart := len(c.instructions)
		jumpDone := c.emit(code.OpIterNext, 0)

		c.symbolTable.EnterBlock()
		itemSym := c.symbolTable.Define(node.ItemName)
		c.storeSymbol(itemSym)
		for _, stmt := range node.Body {
			if stmt != nil {
				if err := c.Compile(stmt); err != nil {
					c.symbolTable.ExitBlock()
					return err
				}
			}
		}
		c.symbolTable.ExitBlock()

		c.setPosition(node.Token)
		c.emit(code.OpJump, loopStart)
		c.changeOperand(jumpDone, len(c.instructions))
	}
	return nil
}

func (c *Compiler) compileProgram(program *ast.Program) error {
	for _, stmt := range program.Statements {
		if def, ok := stmt.(*ast.FunctionDefinition); ok {
			if err := c.declareFunction(def); err != nil {
				return err
			}
		}
	}
	for _, stmt := range program.Statements {
		if stmt != nil {
			if err := c.Compile(stmt); err != nil {
				return err
			}
		}
	}
	return c.err
}

func (c *Compiler) declareFunction(def *ast.FunctionDefinition) error {
	if _, _, isBuiltin := stdlib.Lookup(def.Name); isBuiltin {
		return posErr(def.Token, "'%s' is a built-in function and cannot be redefined", def.Name)
	}
	if _, isHost := c.state.hostFuncIndex[def.Name]; isHost {
		return posErr(def.Token, "'%s' is a host function and cannot be redefined", def.Name)
	}
	if _, exists := c.state.funcIndex[def.Name]; exists {
		return posErr(def.Token, "a function named '%s' already exists", def.Name)
	}
	c.state.funcIndex[def.Name] = len(c.state.Functions)
	c.state.Functions = append(c.state.Functions, &code.Function{Name: def.Name, Params: def.Params})
	return nil
}

func (c *Compiler) compileFunction(def *ast.FunctionDefinition) error {
	idx, ok := c.state.funcIndex[def.Name]
	if !ok {
		if err := c.declareFunction(def); err != nil {
			return err
		}
		idx = c.state.funcIndex[def.Name]
	}
	fn := c.state.Functions[idx]

	savedIns, savedLines, savedSources, savedLine, savedSourceID := c.instructions, c.lines, c.sources, c.curLine, c.curSourceID
	savedTable, savedIn := c.symbolTable, c.inFunction
	defer func() {
		c.instructions, c.lines, c.sources, c.curLine, c.curSourceID = savedIns, savedLines, savedSources, savedLine, savedSourceID
		c.symbolTable, c.inFunction = savedTable, savedIn
	}()

	locals := NewEnclosedSymbolTable(c.state.Symbols)
	c.instructions, c.lines, c.sources, c.curLine, c.curSourceID = code.Instruction{}, nil, nil, 0, 0
	c.symbolTable, c.inFunction = locals, true

	for _, param := range def.Params {
		locals.Define(param)
	}
	c.setPosition(def.Token)
	for _, stmt := range def.Body {
		if stmt != nil {
			if err := c.Compile(stmt); err != nil {
				return err
			}
		}
	}
	c.emit(code.OpNull)
	c.emit(code.OpReturn)

	fn.NumLocals = locals.TotalDefinitions()
	fn.LocalNames = locals.Names()
	fn.Instructions = c.instructions
	fn.Lines = c.lines
	fn.Sources = c.sources
	return nil
}

func (c *Compiler) compileCall(node *ast.CallExpression) error {
	if idx, ok := c.state.funcIndex[node.Name]; ok {
		fn := c.state.Functions[idx]
		if len(node.Arguments) != len(fn.Params) {
			return posErr(node.Token, "%s but was given %d", describeArity(fn.Name, fn.Params), len(node.Arguments))
		}
		for _, arg := range node.Arguments {
			if err := c.Compile(arg); err != nil {
				return err
			}
		}
		c.emit(code.OpCall, idx)
		return nil
	}

	if b, bIdx, ok := stdlib.Lookup(node.Name); ok {
		if len(node.Arguments) != len(b.Params) {
			return posErr(node.Token, "%s but was given %d", describeArity(b.Name, b.Params), len(node.Arguments))
		}
		for _, arg := range node.Arguments {
			if err := c.Compile(arg); err != nil {
				return err
			}
		}
		c.emit(code.OpCallBuiltin, bIdx)
		return nil
	}

	if hIdx, ok := c.state.hostFuncIndex[node.Name]; ok {
		for _, arg := range node.Arguments {
			if err := c.Compile(arg); err != nil {
				return err
			}
		}
		c.emit(code.OpCallHost, hIdx, len(node.Arguments))
		return nil
	}

	return posErr(node.Token, "undefined function '%s'", node.Name)
}

func describeArity(name string, params []string) string {
	switch len(params) {
	case 0:
		return fmt.Sprintf("'%s' takes no values", name)
	case 1:
		return fmt.Sprintf("'%s' takes 1 value (%s)", name, params[0])
	}
	return fmt.Sprintf("'%s' takes %d values (%s)", name, len(params), strings.Join(params, ", "))
}

func (c *Compiler) compileInfix(node *ast.InfixExpression) error {
	switch node.Operator {
	case "and":
		if err := c.Compile(node.Left); err != nil {
			return err
		}
		jumpFalse1 := c.emit(code.OpJumpIfFalse, 0)
		if err := c.Compile(node.Right); err != nil {
			return err
		}
		jumpFalse2 := c.emit(code.OpJumpIfFalse, 0)
		c.emit(code.OpTrue)
		jumpEnd := c.emit(code.OpJump, 0)
		falsePos := len(c.instructions)
		c.changeOperand(jumpFalse1, falsePos)
		c.changeOperand(jumpFalse2, falsePos)
		c.emit(code.OpFalse)
		c.changeOperand(jumpEnd, len(c.instructions))
		return nil

	case "or":
		if err := c.Compile(node.Left); err != nil {
			return err
		}
		c.emit(code.OpNot)
		jumpTrue1 := c.emit(code.OpJumpIfFalse, 0)
		if err := c.Compile(node.Right); err != nil {
			return err
		}
		c.emit(code.OpNot)
		jumpTrue2 := c.emit(code.OpJumpIfFalse, 0)
		c.emit(code.OpFalse)
		jumpEnd := c.emit(code.OpJump, 0)
		truePos := len(c.instructions)
		c.changeOperand(jumpTrue1, truePos)
		c.changeOperand(jumpTrue2, truePos)
		c.emit(code.OpTrue)
		c.changeOperand(jumpEnd, len(c.instructions))
		return nil
	}

	if err := c.Compile(node.Left); err != nil {
		return err
	}
	if err := c.Compile(node.Right); err != nil {
		return err
	}

	switch node.Operator {
	case "+":
		c.emit(code.OpAdd)
	case "-":
		c.emit(code.OpSub)
	case "*":
		c.emit(code.OpMul)
	case "/":
		c.emit(code.OpDiv)
	case "%":
		c.emit(code.OpMod)
	case "==":
		c.emit(code.OpEqual)
	case "!=":
		c.emit(code.OpEqual)
		c.emit(code.OpNot)
	case ">":
		c.emit(code.OpGreaterThan)
	case "<":
		c.emit(code.OpLessThan)
	case ">=":
		c.emit(code.OpLessThan)
		c.emit(code.OpNot)
	case "<=":
		c.emit(code.OpGreaterThan)
		c.emit(code.OpNot)
	default:
		return posErr(node.Token, "unknown operator: %s", node.Operator)
	}
	return nil
}

func (c *Compiler) compileBlock(stmts []ast.Statement) error {
	c.symbolTable.EnterBlock()
	defer c.symbolTable.ExitBlock()
	for _, stmt := range stmts {
		if stmt != nil {
			if err := c.Compile(stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Compiler) loadSymbol(s Symbol) {
	if s.Scope == LocalScope {
		c.emit(code.OpGetLocal, s.Index)
	} else {
		c.emit(code.OpGetVar, s.Index)
	}
}

func (c *Compiler) storeSymbol(s Symbol) {
	if s.Scope == LocalScope {
		c.emit(code.OpSetLocal, s.Index)
	} else {
		c.emit(code.OpSetVar, s.Index)
	}
}

func (c *Compiler) clearSymbol(s Symbol) {
	if s.Scope == LocalScope {
		c.emit(code.OpClearLocal, s.Index)
	} else {
		c.emit(code.OpClearVar, s.Index)
	}
}

func (c *Compiler) addConstant(obj object.Object) int {
	if key, ok := makeConstKey(obj); ok {
		if idx, exists := c.state.constIndex[key]; exists {
			return idx
		}
		idx := len(c.state.Constants)
		c.state.Constants = append(c.state.Constants, obj)
		c.state.constIndex[key] = idx
		return idx
	}
	c.state.Constants = append(c.state.Constants, obj)
	return len(c.state.Constants) - 1
}

func (c *Compiler) setPosition(tok token.Token) {
	if tok.Line > 0 {
		c.curLine = tok.Line
	}
	if id, ok := c.state.sourceIndex[tok.Source]; ok {
		c.curSourceID = id
		return
	}
	c.curSourceID = len(c.state.Sources)
	c.state.Sources = append(c.state.Sources, tok.Source)
	c.state.sourceIndex[tok.Source] = c.curSourceID
}

func (c *Compiler) checkOperands(op code.Opcode, operands []int) {
	if c.err != nil {
		return
	}
	def := code.DefinitionOf(op)
	if def == nil {
		return
	}
	for i, o := range operands {
		if i >= len(def.OperandWidths) {
			continue
		}
		switch def.OperandWidths[i] {
		case 4:
			if o < 0 || o > code.MaxOperand {
				c.err = fmt.Errorf("program too large: operand %d of %s does not fit in 32 bits (limit %d)", o, def.Name, code.MaxOperand)
				return
			}
		case 2:
			if o < 0 || o > 0xFFFF {
				c.err = fmt.Errorf("program too large: operand %d of %s does not fit in 16 bits (limit %d)", o, def.Name, 0xFFFF)
				return
			}
		}
	}
}

func (c *Compiler) emit(op code.Opcode, operands ...int) int {
	c.checkOperands(op, operands)
	ins := code.Make(op, operands...)
	pos := len(c.instructions)
	if c.curLine > 0 && (len(c.lines) == 0 || c.lines[len(c.lines)-1].Line != c.curLine) {
		c.lines = append(c.lines, code.LineEntry{Offset: pos, Line: c.curLine})
	}
	if len(c.sources) == 0 || c.sources[len(c.sources)-1].SourceID != c.curSourceID {
		c.sources = append(c.sources, code.SourceEntry{Offset: pos, SourceID: c.curSourceID})
	}
	c.instructions = append(c.instructions, ins...)
	return pos
}

func (c *Compiler) changeOperand(opPos int, operand int) {
	op := code.Opcode(c.instructions[opPos])
	c.checkOperands(op, []int{operand})
	newInstruction := code.Make(op, operand)
	copy(c.instructions[opPos:], newInstruction)
}

func (c *Compiler) Bytecode() *code.Bytecode {
	return &code.Bytecode{
		Instructions: c.instructions,
		Constants:    c.state.Constants,
		VarNames:     c.state.Symbols.Names(),
		Functions:    c.state.Functions,
		HostFuncs:    c.state.HostFuncs,
		Lines:        c.lines,
		SourceTable:  c.state.Sources,
		Sources:      c.sources,
	}
}
