package vm

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/code"
)

func run(t *testing.T, bc *code.Bytecode) (string, error) {
	t.Helper()
	m := New(bc)
	var out bytes.Buffer
	m.Out = &out
	err := m.Run()
	return out.String(), err
}

func program(parts ...code.Instruction) code.Instruction {
	var ins code.Instruction
	for _, p := range parts {
		ins = append(ins, p...)
	}
	return ins
}

func TestStackOverflowIsACleanError(t *testing.T) {
	var ins code.Instruction
	for i := 0; i < StackSize+10; i++ {
		ins = append(ins, code.Make(code.OpTrue)...)
	}
	_, err := run(t, &code.Bytecode{Instructions: ins})
	var re *RuntimeError
	if !errors.As(err, &re) || !strings.Contains(re.Message, "stack overflow") {
		t.Errorf("got %v", err)
	}
}

func TestStackUnderflowIsACleanError(t *testing.T) {
	_, err := run(t, &code.Bytecode{Instructions: code.Make(code.OpPop)})
	if err == nil || !strings.Contains(err.Error(), "stack underflow") {
		t.Errorf("got %v", err)
	}
}

func TestUnknownOpcodeIsACleanError(t *testing.T) {
	_, err := run(t, &code.Bytecode{Instructions: code.Instruction{250}})
	if err == nil || !strings.Contains(err.Error(), "unknown opcode 250") {
		t.Errorf("got %v", err)
	}
}

func TestEmptyProgramRuns(t *testing.T) {
	if out, err := run(t, &code.Bytecode{}); err != nil || out != "" {
		t.Errorf("out %q err %v", out, err)
	}
}

func TestCallDepthLimit(t *testing.T) {
	fn := &code.Function{Name: "loop", Instructions: program(code.Make(code.OpCall, 0), code.Make(code.OpNull), code.Make(code.OpReturn))}
	bc := &code.Bytecode{Instructions: code.Make(code.OpCall, 0), Functions: []*code.Function{fn}}
	_, err := run(t, bc)
	var re *RuntimeError
	if !errors.As(err, &re) || !strings.Contains(re.Message, "too many nested calls") {
		t.Fatalf("got %v", err)
	}
	if len(re.Trace) != MaxFrames {
		t.Errorf("trace length %d, want %d", len(re.Trace), MaxFrames)
	}
}

func TestLocalsExhaustTheStackCleanly(t *testing.T) {
	fn := &code.Function{Name: "hog", NumLocals: StackSize/4 + 1,
		Instructions: program(code.Make(code.OpCall, 0), code.Make(code.OpNull), code.Make(code.OpReturn))}
	bc := &code.Bytecode{Instructions: code.Make(code.OpCall, 0), Functions: []*code.Function{fn}}
	_, err := run(t, bc)
	if err == nil || !strings.Contains(err.Error(), "out of room") {
		t.Errorf("got %v", err)
	}
}

func TestMalformedCallsAreCleanErrors(t *testing.T) {
	fn := &code.Function{Name: "f", Params: []string{"a", "b"},
		Instructions: program(code.Make(code.OpNull), code.Make(code.OpReturn))}
	_, err := run(t, &code.Bytecode{Instructions: code.Make(code.OpCall, 0), Functions: []*code.Function{fn}})
	if err == nil || !strings.Contains(err.Error(), "missing call arguments") {
		t.Errorf("missing args: %v", err)
	}
	_, err = run(t, &code.Bytecode{Instructions: code.Make(code.OpCall, 7)})
	if err == nil || !strings.Contains(err.Error(), "unknown function") {
		t.Errorf("unknown function: %v", err)
	}
	bad := &code.Function{Name: "bad", Instructions: code.Make(code.OpNull)}
	_, err = run(t, &code.Bytecode{Instructions: code.Make(code.OpCall, 0), Functions: []*code.Function{bad}})
	if err == nil || !strings.Contains(err.Error(), "without giving back") {
		t.Errorf("fell off the end: %v", err)
	}
}

func TestRuntimeErrorFormatting(t *testing.T) {
	e := &RuntimeError{Message: "boom"}
	for i := 0; i < 20; i++ {
		e.Trace = append(e.Trace, TraceEntry{Function: "f", Line: i + 1})
	}
	e.Trace[19] = TraceEntry{Function: "", Line: 99}
	text := e.Error()
	if !strings.HasPrefix(text, "runtime error: boom") {
		t.Errorf("prefix: %q", text)
	}
	if !strings.Contains(text, "... 9 more calls ...") {
		t.Errorf("middle should be elided:\n%s", text)
	}
	if !strings.Contains(text, "line 1, in f") || !strings.Contains(text, "line 99, in the main program") {
		t.Errorf("ends should be kept:\n%s", text)
	}
	short := &RuntimeError{Message: "x", Trace: []TraceEntry{{Function: "g", Line: 0}, {Function: "", Line: 3}}}
	if got := short.Error(); got != "runtime error: x\n  in g\n  line 3, in the main program" {
		t.Errorf("got %q", got)
	}
}

func TestStepLimitIsPerRun(t *testing.T) {

	ins := code.Make(code.OpJump, 0)
	m := New(&code.Bytecode{Instructions: ins})
	m.MaxSteps = 100
	for i := 0; i < 2; i++ {
		m.LoadProgram(&code.Bytecode{Instructions: ins})
		err := m.Run()
		if err == nil || !strings.Contains(err.Error(), "100 steps") {
			t.Errorf("run %d: %v", i, err)
		}
	}
}

func TestNameOfFallsBackForUnknownSlots(t *testing.T) {
	if nameOf([]string{"a"}, 0) != "a" || nameOf([]string{"a"}, 5) != "#5" || nameOf(nil, -1) != "#-1" {
		t.Error("nameOf")
	}
}
