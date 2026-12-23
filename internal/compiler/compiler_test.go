package compiler

import (
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/code"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/token"
)

func compileWith(t *testing.T, st *State, src string) (*code.Bytecode, error) {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors) > 0 {
		t.Fatalf("syntax errors: %v", p.Errors)
	}
	c := NewWithState(st)
	if err := c.Compile(prog); err != nil {
		return nil, err
	}
	return c.Bytecode(), nil
}

func compile(t *testing.T, src string) (*code.Bytecode, error) {
	return compileWith(t, NewState(), src)
}

func TestFunctionLayout(t *testing.T) {
	bc, err := compile(t, `define f with a.
    check if true.
        create variable named b set to 1.
    end check.
    create variable named c.
    give back a.
end define.`)
	if err != nil {
		t.Fatal(err)
	}
	if len(bc.Functions) != 1 {
		t.Fatalf("functions: %d", len(bc.Functions))
	}
	fn := bc.Functions[0]
	if fn.Name != "f" || len(fn.Params) != 1 {
		t.Errorf("function = %+v", fn)
	}

	if fn.NumLocals != 3 || strings.Join(fn.LocalNames, ",") != "a,b,c" {
		t.Errorf("locals = %d %v", fn.NumLocals, fn.LocalNames)
	}

	if len(bc.Instructions) != 0 {
		t.Errorf("main program should be empty, got:\n%s", bc.Instructions)
	}

	ins := fn.Instructions.String()
	if !strings.HasSuffix(ins, "OpNull\n"+lastLine(ins)) && !strings.Contains(ins, "OpReturn") {
		t.Errorf("function should end with a return:\n%s", ins)
	}
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return lines[len(lines)-1] + "\n"
}

func TestGlobalsInsideFunctionsUseGlobalOpcodes(t *testing.T) {
	bc, err := compile(t, "create variable named g set to 1.\ndefine f with p.\ng is now p.\ngive back g.\nend define.")
	if err != nil {
		t.Fatal(err)
	}
	ins := bc.Functions[0].Instructions.String()
	for _, want := range []string{"OpGetLocal 0", "OpSetVar 0", "OpGetVar 0"} {
		if !strings.Contains(ins, want) {
			t.Errorf("missing %q in:\n%s", want, ins)
		}
	}
	if strings.Contains(ins, "OpSetLocal") {
		t.Errorf("assigning a global must not use a local store:\n%s", ins)
	}
}

func TestLineTables(t *testing.T) {
	bc, err := compile(t, "show 1.\nshow 2.\n\n# gap\nshow 3.")
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, e := range bc.Lines {
		lines = append(lines, e.Line)
	}
	if len(lines) != 3 || lines[0] != 1 || lines[1] != 2 || lines[2] != 5 {
		t.Errorf("lines = %v, want [1 2 5]", lines)
	}
	for i := 1; i < len(bc.Lines); i++ {
		if bc.Lines[i].Offset <= bc.Lines[i-1].Offset {
			t.Errorf("offsets must increase: %+v", bc.Lines)
		}
	}

	bc, err = compile(t, "define f.\n\n    show 1.\n    show 2.\nend define.")
	if err != nil {
		t.Fatal(err)
	}
	fl := bc.Functions[0].Lines
	if len(fl) < 2 || fl[0].Line != 3 || fl[1].Line != 4 {
		t.Errorf("function lines = %+v", fl)
	}
}

func TestCallErrors(t *testing.T) {
	tests := []struct{ name, src, contains string }{
		{"undefined function", "show call nope.", "undefined function 'nope'"},
		{"too many arguments", "define f.\nend define.\nshow call f with 1.", "'f' takes no values but was given 1"},
		{"too few arguments", "define f with a and b.\nend define.\nshow call f with 1.", "'f' takes 2 values (a, b) but was given 1"},
		{"singular wording", "define f with a.\nend define.\nshow call f.", "'f' takes 1 value (a) but was given 0"},
		{"duplicate definition", "define f.\nend define.\ndefine f.\nend define.", "a function named 'f' already exists"},
		{"function used as a variable", "define f.\nend define.\nshow f.", "'f' is a function, not a variable; did you mean: call f?"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(t, tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.contains) {
				t.Errorf("got %v, want it to contain %q", err, tc.contains)
			}
		})
	}
}

func TestGiveBackOutsideFunctionIsRejectedByCompilerToo(t *testing.T) {
	prog := &ast.Program{Statements: []ast.Statement{
		&ast.GiveBackStatement{Token: token.Token{Type: token.GIVE_BACK, Literal: "give back", Line: 1, Col: 1}},
	}}
	if err := NewWithState(NewState()).Compile(prog); err == nil || !strings.Contains(err.Error(), "inside a function") {
		t.Errorf("got %v", err)
	}
}

func TestStateCloneIsolatesFailedCompiles(t *testing.T) {
	base := NewState()
	if _, err := compileWith(t, base, "create variable named a set to 1.\ndefine f.\nend define."); err != nil {
		t.Fatal(err)
	}
	clone := base.Clone()
	if _, err := compileWith(t, clone, "create variable named b set to 2.\ndefine g.\nend define."); err != nil {
		t.Fatal(err)
	}
	if _, ok := base.Symbols.Resolve("b"); ok {
		t.Error("clone leaked a variable into the original")
	}
	if len(base.Functions) != 1 || len(clone.Functions) != 2 {
		t.Errorf("functions: base %d, clone %d", len(base.Functions), len(clone.Functions))
	}
	if _, ok := base.funcIndex["g"]; ok {
		t.Error("clone leaked a function into the original")
	}

	failing := base.Clone()
	if _, err := compileWith(t, failing, "define h.\nshow nope.\nend define."); err == nil {
		t.Fatal("expected a compile error")
	}
	if _, err := compileWith(t, base, "show call f."); err != nil {
		t.Errorf("original state broken: %v", err)
	}
	if _, err := compileWith(t, base, "show call h."); err == nil {
		t.Error("function from the failed compile must not exist in the original")
	}
}

func TestOperandLimitsAndDeduplication(t *testing.T) {
	bc, err := compile(t, strings.Repeat("show 1.\n", 70000))
	if err != nil {
		t.Fatalf("70000 statements should compile with 32-bit operands: %v", err)
	}
	if len(bc.Constants) != 1 {
		t.Errorf("expected 1 deduplicated constant, got %d", len(bc.Constants))
	}
	c := New()
	c.checkOperands(code.OpConstant, []int{code.MaxOperand + 1})
	if c.err == nil || !strings.Contains(c.err.Error(), "too large") {
		t.Errorf("overflow operand: got %v", c.err)
	}
}
