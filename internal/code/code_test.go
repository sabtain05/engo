package code

import (
	"strings"
	"testing"
)

func TestDisassembleRoundTrip(t *testing.T) {
	ins := Instruction{}
	ins = append(ins, Make(OpConstant, 100000)...)
	ins = append(ins, Make(OpAdd)...)
	ins = append(ins, Make(OpJumpIfFalse, 7)...)
	want := "0000 OpConstant 100000\n0005 OpAdd\n0006 OpJumpIfFalse 7\n"
	if got := ins.String(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestDisassemblerTerminatesOnBadBytecode(t *testing.T) {
	if s := (Instruction{255}).String(); !strings.Contains(s, "ERROR") {
		t.Errorf("unknown opcode: got %q", s)
	}
	if s := (Instruction{byte(OpConstant), 0, 0}).String(); !strings.Contains(s, "truncated") {
		t.Errorf("truncated operand: got %q", s)
	}
}

func TestEveryOpcodeHasADefinition(t *testing.T) {
	for op := OpConstant; op <= OpCallHost; op++ {
		if DefinitionOf(op) == nil {
			t.Errorf("opcode %d has no definition", op)
		}
	}
}

func TestLineTable(t *testing.T) {
	table := LineTable{{0, 1}, {5, 2}, {9, 4}}
	cases := map[int]int{0: 1, 3: 1, 4: 1, 5: 2, 8: 2, 9: 4, 100: 4}
	for off, want := range cases {
		if got := table.LineAt(off); got != want {
			t.Errorf("LineAt(%d) = %d, want %d", off, got, want)
		}
	}
	if got := (LineTable{{3, 7}}).LineAt(1); got != 0 {
		t.Errorf("before the first entry should be 0, got %d", got)
	}
	if got := (LineTable{}).LineAt(5); got != 0 {
		t.Errorf("empty table should be 0, got %d", got)
	}
}
