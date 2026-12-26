package vm

import "github.com/sabtain05/engo/internal/code"

type Frame struct {
	fn           *code.Function
	instructions code.Instruction
	sources      code.SourceMap
	ip           int
	basePointer  int
}

func NewFrame(instructions code.Instruction, basePointer int) *Frame {
	return &Frame{instructions: instructions, ip: -1, basePointer: basePointer}
}

func NewFunctionFrame(fn *code.Function, basePointer int) *Frame {
	return &Frame{fn: fn, instructions: fn.Instructions, ip: -1, basePointer: basePointer}
}
