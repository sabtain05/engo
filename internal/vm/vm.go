package vm

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sabtain05/engo/internal/code"
	"github.com/sabtain05/engo/internal/object"
	"github.com/sabtain05/engo/internal/stdlib"
)

const (
	StackSize          = 1 << 16
	MaxFrames          = 10000
	initialGlobalsSize = 256
)

type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("exit status %d", e.Code)
}

type Limits struct {
	MaxSteps          int64
	Timeout           time.Duration
	MaxCollectionSize int
	MaxTextLen        int
	MaxOutputBytes    int
	IO                stdlib.IOPolicy
	DOM               stdlib.DOMBridge
	Args              []string
}

type handler struct {
	frameIndex int
	sp         int
	catchIP    int
}

type vmError struct{ msg string }

type HostFunc func(args ...object.Object) (object.Object, error)

type VM struct {
	constants     []object.Object
	varNames      []string
	functions     []*code.Function
	hostFuncNames []string
	lines         code.LineTable
	sourceTable   []string
	stack         []object.Object
	sp            int
	globals       []object.Object

	frames      []*Frame
	framesIndex int
	handlers    []handler

	In                io.Reader
	inReader          *bufio.Reader
	inSource          io.Reader
	Out               io.Writer
	MaxSteps          int64
	Timeout           time.Duration
	MaxCollectionSize int
	MaxTextLen        int
	MaxOutputBytes    int
	outputBytes       int
	IO                stdlib.IOPolicy
	DOM               stdlib.DOMBridge
	Args              []string
	HostFuncs         map[string]HostFunc
}

func New(bytecode *code.Bytecode) *VM {
	vm := &VM{
		stack:   make([]object.Object, StackSize),
		globals: make([]object.Object, initialGlobalsSize),
		frames:  make([]*Frame, MaxFrames),
		In:      os.Stdin,
		Out:     os.Stdout,
	}
	vm.LoadProgram(bytecode)
	return vm
}

func (vm *VM) SetLimits(l Limits) {
	vm.MaxSteps = l.MaxSteps
	vm.Timeout = l.Timeout
	vm.MaxCollectionSize = l.MaxCollectionSize
	vm.MaxTextLen = l.MaxTextLen
	vm.MaxOutputBytes = l.MaxOutputBytes
	vm.IO = l.IO
	vm.DOM = l.DOM
	vm.Args = l.Args
}

func (vm *VM) effectiveMaxText() int {
	if vm.MaxTextLen > 0 {
		return vm.MaxTextLen
	}
	return object.DefaultMaxTextLen
}

func (vm *VM) checkText(o object.Object) error {
	if s, ok := o.(*object.String); ok {
		limit := vm.effectiveMaxText()
		if len(s.Value) > limit {
			return vm.fail("text exceeds maximum length (%d bytes)", limit)
		}
	}
	return nil
}

func (vm *VM) LoadProgram(bytecode *code.Bytecode) {
	vm.constants = bytecode.Constants
	vm.varNames = bytecode.VarNames
	vm.functions = bytecode.Functions
	vm.hostFuncNames = bytecode.HostFuncs
	vm.lines = bytecode.Lines
	vm.frames[0] = NewFrame(bytecode.Instructions, 0)
	vm.frames[0].sources = bytecode.Sources
	vm.sourceTable = bytecode.SourceTable
	vm.framesIndex = 1
	vm.sp = 0
	vm.handlers = vm.handlers[:0]
}

func (vm *VM) SetGlobal(name string, val object.Object) bool {
	for slot, vn := range vm.varNames {
		if vn == name {
			vm.ensureGlobal(slot)
			vm.globals[slot] = val
			return true
		}
	}
	return false
}

func (vm *VM) Globals() map[string]object.Object {
	out := make(map[string]object.Object, len(vm.varNames))
	for slot, name := range vm.varNames {
		if slot < len(vm.globals) && vm.globals[slot] != nil {
			out[name] = vm.globals[slot]
		}
	}
	return out
}

func (vm *VM) StackDepth() int { return vm.sp }

func (vm *VM) FunctionArity(name string) (int, bool) {
	for _, fn := range vm.functions {
		if fn.Name == name {
			return len(fn.Params), true
		}
	}
	return 0, false
}

func (vm *VM) CallFunction(name string, args ...object.Object) (object.Object, error) {
	fnIdx := -1
	for i, fn := range vm.functions {
		if fn.Name == name {
			fnIdx = i
			break
		}
	}
	if fnIdx < 0 {
		return nil, fmt.Errorf("unknown Engo function %q", name)
	}
	fn := vm.functions[fnIdx]
	if len(args) != len(fn.Params) {
		return nil, fmt.Errorf("function %q expects %d argument(s), got %d", name, len(fn.Params), len(args))
	}
	for i, arg := range args {
		vm.stack[i] = arg
	}
	vm.frames[0] = NewFrame(code.Make(code.OpCall, fnIdx), 0)
	vm.framesIndex = 1
	if err := vm.runFrom(len(args)); err != nil {
		return nil, err
	}
	if vm.sp > 0 {
		return vm.pop(), nil
	}
	return object.Nothing, nil
}

func (vm *VM) ensureGlobal(slot int) {
	if slot < len(vm.globals) {
		return
	}
	newSize := len(vm.globals) * 2
	if newSize <= slot {
		newSize = slot + 1
	}
	grown := make([]object.Object, newSize)
	copy(grown, vm.globals)
	vm.globals = grown
}

func (vm *VM) checkCollection(o object.Object) error {
	if vm.MaxCollectionSize <= 0 {
		return nil
	}
	switch v := o.(type) {
	case *object.List:
		if len(v.Elements) > vm.MaxCollectionSize {
			return vm.fail("list size %d exceeds sandbox limit (%d)", len(v.Elements), vm.MaxCollectionSize)
		}
	case *object.Map:
		if len(v.Pairs) > vm.MaxCollectionSize {
			return vm.fail("map size %d exceeds sandbox limit (%d)", len(v.Pairs), vm.MaxCollectionSize)
		}
	}
	return nil
}

func (vm *VM) readLine() (string, error) {
	src := vm.In
	if src == nil {
		src = os.Stdin
	}
	if vm.inReader == nil || vm.inSource != src {
		vm.inReader = bufio.NewReader(src)
		vm.inSource = src
	}
	line, err := vm.inReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	return line, nil
}

func nameOf(names []string, slot int) string {
	if slot >= 0 && slot < len(names) {
		return names[slot]
	}
	return fmt.Sprintf("#%d", slot)
}

func (vm *VM) fail(format string, args ...interface{}) error {
	e := &RuntimeError{Message: fmt.Sprintf(format, args...)}
	for i := vm.framesIndex - 1; i >= 0; i-- {
		f := vm.frames[i]
		entry := TraceEntry{}
		if f.fn != nil {
			entry.Function = f.fn.Name
			entry.Line = f.fn.Lines.LineAt(f.ip)
			entry.File = vm.sourceName(f.sources.SourceIDAt(f.ip))
		} else {
			entry.Line = vm.lines.LineAt(f.ip)
			entry.File = vm.sourceName(f.sources.SourceIDAt(f.ip))
		}
		e.Trace = append(e.Trace, entry)
	}
	return e
}

func (vm *VM) sourceName(sourceID int) string {
	if sourceID > 0 && sourceID < len(vm.sourceTable) {
		return vm.sourceTable[sourceID]
	}
	return ""
}

func (vm *VM) handleError(msg string) error {
	if len(vm.handlers) == 0 {
		return vm.fail("%s", msg)
	}
	h := vm.handlers[len(vm.handlers)-1]
	vm.handlers = vm.handlers[:len(vm.handlers)-1]
	vm.framesIndex = h.frameIndex
	vm.sp = h.sp
	vm.push(&object.String{Value: msg})
	vm.frames[vm.framesIndex-1].ip = h.catchIP - 1
	return nil
}

func (vm *VM) writeOutput(output string) error {
	if vm.MaxOutputBytes > 0 && len(output) > vm.MaxOutputBytes-vm.outputBytes {
		return vm.fail("output exceeds maximum length (%d bytes)", vm.MaxOutputBytes)
	}
	vm.outputBytes += len(output)
	fmt.Fprint(vm.Out, output)
	return nil
}

func (vm *VM) Run() error {
	return vm.runFrom(0)
}

func (vm *VM) runFrom(initialSP int) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if ve, ok := r.(vmError); ok {
				err = vm.fail("%s", ve.msg)
				return
			}
			panic(r)
		}
	}()

	vm.sp = initialSP
	vm.handlers = vm.handlers[:0]
	vm.outputBytes = 0
	var steps int64
	var deadline time.Time
	if vm.Timeout > 0 {
		deadline = time.Now().Add(vm.Timeout)
	}

	for {
		frame := vm.frames[vm.framesIndex-1]
		ins := frame.instructions

		if frame.ip >= len(ins)-1 {
			if vm.framesIndex == 1 {
				return nil
			}
			return vm.fail("a function ended without giving back a value (compiler bug)")
		}

		frame.ip++
		ip := frame.ip
		op := code.Opcode(ins[ip])

		steps++
		if vm.MaxSteps > 0 && steps > vm.MaxSteps {
			return vm.fail("the program ran for more than %d steps and was stopped (infinite loop?)", vm.MaxSteps)
		}
		if !deadline.IsZero() && steps&1023 == 0 && time.Now().After(deadline) {
			return vm.fail("the program exceeded the time limit of %s and was stopped", vm.Timeout)
		}

		switch op {
		case code.OpConstant:
			constIndex := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			vm.push(vm.constants[constIndex])

		case code.OpTrue:
			vm.push(object.True)

		case code.OpFalse:
			vm.push(object.False)

		case code.OpNull:
			vm.push(object.Nothing)

		case code.OpSetVar:
			slot := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			vm.ensureGlobal(slot)
			vm.globals[slot] = vm.pop()

		case code.OpClearVar:
			slot := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			vm.ensureGlobal(slot)
			vm.globals[slot] = nil

		case code.OpGetVar:
			slot := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			vm.ensureGlobal(slot)
			val := vm.globals[slot]
			if val == nil {
				name := nameOf(vm.varNames, slot)
				if err := vm.handleError(fmt.Sprintf("'%s' has no value yet (give it one with: %s is now <value>.)", name, name)); err != nil {
					return err
				}
				continue
			}
			vm.push(val)

		case code.OpSetLocal:
			slot := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			vm.stack[frame.basePointer+slot] = vm.pop()

		case code.OpClearLocal:
			slot := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			vm.stack[frame.basePointer+slot] = nil

		case code.OpGetLocal:
			slot := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			val := vm.stack[frame.basePointer+slot]
			if val == nil {
				name := nameOf(frame.fn.LocalNames, slot)
				if err := vm.handleError(fmt.Sprintf("'%s' has no value yet (give it one with: %s is now <value>.)", name, name)); err != nil {
					return err
				}
				continue
			}
			vm.push(val)

		case code.OpCall:
			fnIndex := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			if fnIndex >= len(vm.functions) {
				return vm.fail("call to unknown function #%d (compiler bug)", fnIndex)
			}
			fn := vm.functions[fnIndex]
			if vm.framesIndex >= MaxFrames {
				return vm.fail("too many nested calls (limit %d); is a function calling itself forever?", MaxFrames)
			}
			base := vm.sp - len(fn.Params)
			if base < 0 {
				return vm.fail("missing call arguments (compiler bug)")
			}
			if base+fn.NumLocals > StackSize {
				return vm.fail("out of room for variables; calls are nested too deeply")
			}
			for i := vm.sp; i < base+fn.NumLocals; i++ {
				vm.stack[i] = nil
			}
			vm.sp = base + fn.NumLocals
			vm.frames[vm.framesIndex] = NewFunctionFrame(fn, base)
			vm.frames[vm.framesIndex].sources = fn.Sources
			vm.framesIndex++

		case code.OpCallBuiltin:
			bIdx := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			b, ok := stdlib.ByIndex(bIdx)
			if !ok {
				return vm.fail("call to unknown built-in #%d (compiler bug)", bIdx)
			}
			nArgs := len(b.Params)
			if vm.sp < nArgs {
				return vm.fail("missing call arguments (compiler bug)")
			}
			args := make([]object.Object, nArgs)
			copy(args, vm.stack[vm.sp-nArgs:vm.sp])
			vm.sp -= nArgs
			var res object.Object
			var err error
			switch {
			case stdlib.IsFileIOBuiltin(b.Name):
				res, err = stdlib.CallFileIO(b.Name, vm.IO, args...)
			case stdlib.IsDOMBuiltin(b.Name):
				res, err = stdlib.CallDOM(b.Name, vm.DOM, args...)
			case b.Name == "time.sleep":
				iv, ok := args[0].(*object.Integer)
				if !ok {
					err = fmt.Errorf("'time.sleep' expects a whole number, got %s", object.TypeName(args[0]))
				} else if iv.Value < 0 || iv.Value > 60_000 {
					err = fmt.Errorf("'time.sleep' expects 0 to 60000 milliseconds, got %d", iv.Value)
				} else {
					dur := time.Duration(iv.Value) * time.Millisecond
					if !deadline.IsZero() {
						rem := time.Until(deadline)
						if rem <= 0 {
							return vm.fail("the program exceeded the time limit of %s and was stopped", vm.Timeout)
						}
						if dur > rem {
							timer := time.NewTimer(rem)
							<-timer.C
							return vm.fail("the program exceeded the time limit of %s and was stopped", vm.Timeout)
						}
					}
					timer := time.NewTimer(dur)
					<-timer.C
					res = object.Nothing
				}
			case b.Name == "sys.args":
				out := make([]object.Object, len(vm.Args))
				for i, a := range vm.Args {
					out[i] = &object.String{Value: a}
				}
				res = &object.List{Elements: out}
			case b.Name == "sys.env":
				key, ok := args[0].(*object.String)
				if !ok {
					err = fmt.Errorf("'sys.env' expects text, got %s", object.TypeName(args[0]))
				} else {
					val, lerr := vm.IO.LookupEnv(key.Value)
					if lerr != nil {
						return vm.fail("%s", lerr.Error())
					}
					res = &object.String{Value: val}
				}
			case b.Name == "sys.read_line":
				line, rerr := vm.readLine()
				if rerr != nil {
					err = rerr
				} else {
					res = &object.String{Value: line}
				}
			case b.Name == "sys.exit":
				iv, ok := args[0].(*object.Integer)
				if !ok {
					err = fmt.Errorf("'sys.exit' expects a whole number, got %s", object.TypeName(args[0]))
				} else if iv.Value < 0 || iv.Value > 255 {
					err = fmt.Errorf("'sys.exit' expects an exit code between 0 and 255, got %d", iv.Value)
				} else {
					return &ExitError{Code: int(iv.Value)}
				}
			default:
				res, err = b.Fn(args...)
			}
			if err != nil {
				if errors.Is(err, stdlib.ErrSecurityPolicy) {
					return vm.fail("%s", err.Error())
				}
				if herr := vm.handleError(err.Error()); herr != nil {
					return herr
				}
				continue
			}
			if cerr := vm.checkCollection(res); cerr != nil {
				return cerr
			}
			if terr := vm.checkText(res); terr != nil {
				return terr
			}
			vm.push(res)

		case code.OpCallHost:
			hIdx := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			nArgs := int(binary.BigEndian.Uint32(ins[ip+5 : ip+9]))
			frame.ip += 8
			if hIdx < 0 || hIdx >= len(vm.hostFuncNames) {
				return vm.fail("call to unknown host function #%d (compiler bug)", hIdx)
			}
			hName := vm.hostFuncNames[hIdx]
			if vm.sp < nArgs {
				return vm.fail("missing call arguments (compiler bug)")
			}
			args := make([]object.Object, nArgs)
			copy(args, vm.stack[vm.sp-nArgs:vm.sp])
			vm.sp -= nArgs
			fn := vm.HostFuncs[hName]
			if fn == nil {
				return vm.fail("host function '%s' is not bound at runtime", hName)
			}
			res, err := fn(args...)
			if err != nil {
				if errors.Is(err, stdlib.ErrSecurityPolicy) {
					return vm.fail("%s", err.Error())
				}
				if herr := vm.handleError(err.Error()); herr != nil {
					return herr
				}
				continue
			}
			if res == nil {
				res = object.Nothing
			}
			if cerr := vm.checkCollection(res); cerr != nil {
				return cerr
			}
			if terr := vm.checkText(res); terr != nil {
				return terr
			}
			vm.push(res)

		case code.OpReturn:
			for len(vm.handlers) > 0 && vm.handlers[len(vm.handlers)-1].frameIndex >= vm.framesIndex {
				vm.handlers = vm.handlers[:len(vm.handlers)-1]
			}
			result := vm.pop()
			vm.sp = frame.basePointer
			vm.framesIndex--
			vm.push(result)

		case code.OpPushHandler:
			catchIP := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			vm.handlers = append(vm.handlers, handler{
				frameIndex: vm.framesIndex,
				sp:         vm.sp,
				catchIP:    catchIP,
			})

		case code.OpPopHandler:
			if len(vm.handlers) > 0 {
				vm.handlers = vm.handlers[:len(vm.handlers)-1]
			}

		case code.OpRaise:
			val := vm.pop()
			if err := vm.handleError(object.Display(val)); err != nil {
				return err
			}

		case code.OpBuildList:
			n := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			if vm.sp < n {
				return vm.fail("stack underflow (compiler bug)")
			}
			elems := make([]object.Object, n)
			copy(elems, vm.stack[vm.sp-n:vm.sp])
			vm.sp -= n
			list := &object.List{Elements: elems}
			if cerr := vm.checkCollection(list); cerr != nil {
				return cerr
			}
			vm.push(list)

		case code.OpBuildMap:
			n := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			total := n * 2
			if vm.sp < total {
				return vm.fail("stack underflow (compiler bug)")
			}
			start := vm.sp - total
			pairs := make(map[object.MapKey]object.MapPair, n)
			var keyErr error
			for i := 0; i < total; i += 2 {
				kObj := vm.stack[start+i]
				vObj := vm.stack[start+i+1]
				mk, err := object.MakeMapKey(kObj)
				if err != nil {
					keyErr = err
					break
				}
				pairs[mk] = object.MapPair{Key: kObj, Value: vObj}
			}
			vm.sp = start
			if keyErr != nil {
				if err := vm.handleError(keyErr.Error()); err != nil {
					return err
				}
				continue
			}
			m := &object.Map{Pairs: pairs}
			if cerr := vm.checkCollection(m); cerr != nil {
				return cerr
			}
			vm.push(m)

		case code.OpIndex:
			idx := vm.pop()
			target := vm.pop()
			res, err := object.Index(target, idx)
			if err != nil {
				if herr := vm.handleError(err.Error()); herr != nil {
					return herr
				}
				continue
			}
			vm.push(res)

		case code.OpSetIndex:
			val := vm.pop()
			idx := vm.pop()
			target := vm.pop()
			if err := object.SetIndex(target, idx, val); err != nil {
				if herr := vm.handleError(err.Error()); herr != nil {
					return herr
				}
				continue
			}
			if cerr := vm.checkCollection(target); cerr != nil {
				return cerr
			}

		case code.OpIterInit:
			col := vm.pop()
			items, err := object.IterableItems(col)
			if err != nil {
				if herr := vm.handleError(err.Error()); herr != nil {
					return herr
				}
				continue
			}
			vm.push(&object.Iterator{Items: items})

		case code.OpIterNext:
			jumpDone := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			if vm.sp == 0 {
				return vm.fail("stack underflow (compiler bug)")
			}
			it, ok := vm.stack[vm.sp-1].(*object.Iterator)
			if !ok {
				return vm.fail("expected iterator on stack (compiler bug)")
			}
			if it.Index >= len(it.Items) {
				vm.pop()
				frame.ip = jumpDone - 1
			} else {
				item := it.Items[it.Index]
				it.Index++
				vm.push(item)
			}

		case code.OpAsk:
			prompt := vm.pop()
			if err := vm.writeOutput(object.Display(prompt)); err != nil {
				return err
			}
			line, err := vm.readLine()
			if err != nil {
				if herr := vm.handleError(fmt.Sprintf("could not read input: %s", err)); herr != nil {
					return herr
				}
				continue
			}
			vm.push(&object.String{Value: line})

		case code.OpAdd, code.OpSub, code.OpMul, code.OpDiv, code.OpMod:
			right := vm.pop()
			left := vm.pop()
			res, err := object.ArithWithMaxText(arithOps[op], left, right, vm.effectiveMaxText())
			if err != nil {
				if errors.Is(err, object.ErrTextTooLong) {
					return vm.fail("%s", err.Error())
				}
				if herr := vm.handleError(err.Error()); herr != nil {
					return herr
				}
				continue
			}
			if cerr := vm.checkCollection(res); cerr != nil {
				return cerr
			}
			if terr := vm.checkText(res); terr != nil {
				return terr
			}
			vm.push(res)

		case code.OpEqual, code.OpGreaterThan, code.OpLessThan:
			right := vm.pop()
			left := vm.pop()
			res, err := object.Compare(compareOps[op], left, right)
			if err != nil {
				if herr := vm.handleError(err.Error()); herr != nil {
					return herr
				}
				continue
			}
			vm.push(res)

		case code.OpNot:
			vm.push(object.Not(vm.pop()))

		case code.OpMinus:
			res, err := object.Negate(vm.pop())
			if err != nil {
				if herr := vm.handleError(err.Error()); herr != nil {
					return herr
				}
				continue
			}
			vm.push(res)

		case code.OpJump:
			pos := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip = pos - 1

		case code.OpJumpIfFalse:
			pos := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
			frame.ip += 4
			if !object.IsTruthy(vm.pop()) {
				frame.ip = pos - 1
			}

		case code.OpPrint:
			if err := vm.writeOutput(object.Display(vm.pop()) + "\n"); err != nil {
				return err
			}

		case code.OpPop:
			vm.pop()

		default:
			return vm.fail("unknown opcode %d at offset %d", op, ip)
		}
	}
}

var arithOps = map[code.Opcode]string{
	code.OpAdd: "+", code.OpSub: "-", code.OpMul: "*", code.OpDiv: "/", code.OpMod: "%",
}

var compareOps = map[code.Opcode]string{
	code.OpEqual: "==", code.OpGreaterThan: ">", code.OpLessThan: "<",
}

func (vm *VM) push(o object.Object) {
	if vm.sp >= StackSize {
		panic(vmError{"stack overflow"})
	}
	vm.stack[vm.sp] = o
	vm.sp++
}

func (vm *VM) pop() object.Object {
	if vm.sp == 0 {
		panic(vmError{"stack underflow (compiler bug)"})
	}
	o := vm.stack[vm.sp-1]
	vm.sp--
	return o
}
