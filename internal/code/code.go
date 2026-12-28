package code

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/sabtain05/engo/internal/object"
)

type Opcode byte

const (
	OpConstant Opcode = iota
	OpTrue
	OpFalse
	OpNull
	OpSetVar
	OpGetVar
	OpClearVar
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpEqual
	OpGreaterThan
	OpLessThan
	OpNot
	OpMinus
	OpJumpIfFalse
	OpJump
	OpPop
	OpPrint
	OpGetLocal
	OpSetLocal
	OpClearLocal
	OpCall
	OpReturn
	OpBuildList
	OpBuildMap
	OpIndex
	OpSetIndex
	OpIterInit
	OpIterNext
	OpAsk
	OpCallBuiltin
	OpPushHandler
	OpPopHandler
	OpRaise
	OpCallHost
)

const MaxOperand = 0x7FFFFFFF

type Definition struct {
	Name          string
	OperandWidths []int
}

var definitions = map[Opcode]*Definition{
	OpConstant:    {"OpConstant", []int{4}},
	OpTrue:        {"OpTrue", []int{}},
	OpFalse:       {"OpFalse", []int{}},
	OpNull:        {"OpNull", []int{}},
	OpSetVar:      {"OpSetVar", []int{4}},
	OpGetVar:      {"OpGetVar", []int{4}},
	OpClearVar:    {"OpClearVar", []int{4}},
	OpAdd:         {"OpAdd", []int{}},
	OpSub:         {"OpSub", []int{}},
	OpMul:         {"OpMul", []int{}},
	OpDiv:         {"OpDiv", []int{}},
	OpMod:         {"OpMod", []int{}},
	OpEqual:       {"OpEqual", []int{}},
	OpGreaterThan: {"OpGreaterThan", []int{}},
	OpLessThan:    {"OpLessThan", []int{}},
	OpNot:         {"OpNot", []int{}},
	OpMinus:       {"OpMinus", []int{}},
	OpJumpIfFalse: {"OpJumpIfFalse", []int{4}},
	OpJump:        {"OpJump", []int{4}},
	OpPop:         {"OpPop", []int{}},
	OpPrint:       {"OpPrint", []int{}},
	OpGetLocal:    {"OpGetLocal", []int{4}},
	OpSetLocal:    {"OpSetLocal", []int{4}},
	OpClearLocal:  {"OpClearLocal", []int{4}},
	OpCall:        {"OpCall", []int{4}},
	OpReturn:      {"OpReturn", []int{}},
	OpBuildList:   {"OpBuildList", []int{4}},
	OpBuildMap:    {"OpBuildMap", []int{4}},
	OpIndex:       {"OpIndex", []int{}},
	OpSetIndex:    {"OpSetIndex", []int{}},
	OpIterInit:    {"OpIterInit", []int{}},
	OpIterNext:    {"OpIterNext", []int{4}},
	OpAsk:         {"OpAsk", []int{}},
	OpCallBuiltin: {"OpCallBuiltin", []int{4}},
	OpPushHandler: {"OpPushHandler", []int{4}},
	OpPopHandler:  {"OpPopHandler", []int{}},
	OpRaise:       {"OpRaise", []int{}},
	OpCallHost:    {"OpCallHost", []int{4, 4}},
}

type LineEntry struct {
	Offset int
	Line   int
}

type LineTable []LineEntry

func (t LineTable) LineAt(offset int) int {
	i := sort.Search(len(t), func(i int) bool { return t[i].Offset > offset })
	if i == 0 {
		return 0
	}
	return t[i-1].Line
}

type SourceEntry struct {
	Offset   int
	SourceID int
}

type SourceMap []SourceEntry

func (m SourceMap) SourceIDAt(offset int) int {
	i := sort.Search(len(m), func(i int) bool { return m[i].Offset > offset })
	if i == 0 {
		return 0
	}
	return m[i-1].SourceID
}

type Function struct {
	Name         string
	Params       []string
	NumLocals    int
	LocalNames   []string
	Instructions Instruction
	Lines        LineTable
	Sources      SourceMap
}

type Bytecode struct {
	Instructions Instruction
	Constants    []object.Object
	VarNames     []string
	Functions    []*Function
	HostFuncs    []string
	Lines        LineTable
	SourceTable  []string
	Sources      SourceMap
}

type Instruction []byte

func Lookup(op byte) (*Definition, error) {
	def, ok := definitions[Opcode(op)]
	if !ok {
		return nil, fmt.Errorf("opcode %d undefined", op)
	}
	return def, nil
}

func DefinitionOf(op Opcode) *Definition { return definitions[op] }

func Make(op Opcode, operands ...int) Instruction {
	def, ok := definitions[op]
	if !ok {
		return Instruction{}
	}

	instructionLen := 1
	for _, width := range def.OperandWidths {
		instructionLen += width
	}

	instruction := make([]byte, instructionLen)
	instruction[0] = byte(op)

	offset := 1
	for i, o := range operands {
		width := def.OperandWidths[i]
		switch width {
		case 4:
			binary.BigEndian.PutUint32(instruction[offset:], uint32(o))
		case 2:
			binary.BigEndian.PutUint16(instruction[offset:], uint16(o))
		case 1:
			instruction[offset] = byte(o)
		}
		offset += width
	}

	return instruction
}

func (ins Instruction) String() string {
	var out bytes.Buffer

	i := 0
	for i < len(ins) {
		def, err := Lookup(ins[i])
		if err != nil {
			fmt.Fprintf(&out, "%04d ERROR: %s\n", i, err)
			return out.String()
		}

		need := 0
		for _, w := range def.OperandWidths {
			need += w
		}
		if i+1+need > len(ins) {
			fmt.Fprintf(&out, "%04d ERROR: truncated %s\n", i, def.Name)
			return out.String()
		}

		operands, read := ReadOperands(def, ins[i+1:])
		fmt.Fprintf(&out, "%04d %s", i, def.Name)

		for _, o := range operands {
			fmt.Fprintf(&out, " %d", o)
		}
		out.WriteByte('\n')

		i += 1 + read
	}

	return out.String()
}

func ReadOperands(def *Definition, ins Instruction) ([]int, int) {
	operands := make([]int, len(def.OperandWidths))
	offset := 0

	for i, width := range def.OperandWidths {
		switch width {
		case 4:
			operands[i] = int(binary.BigEndian.Uint32(ins[offset:]))
		case 2:
			operands[i] = int(binary.BigEndian.Uint16(ins[offset:]))
		case 1:
			operands[i] = int(ins[offset])
		}
		offset += width
	}

	return operands, offset
}
