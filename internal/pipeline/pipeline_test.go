package pipeline_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/eval"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/optimizer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/repl"
	"github.com/sabtain05/engo/internal/vm"
)

const testStepLimit = 5_000_000

func runVM(src string) (string, error) {
	var buf bytes.Buffer
	err := pipeline.RunSourceWithLimit(src, &buf, testStepLimit)
	return buf.String(), err
}

func runEval(src string) (string, error) {
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	if len(p.Errors) > 0 {
		return "", &pipeline.SyntaxErrors{Messages: p.Errors}
	}
	var buf bytes.Buffer
	env := eval.NewEnvironment()
	env.Out = &buf
	res := eval.Eval(program, env)
	if eval.IsError(res) {
		return buf.String(), fmt.Errorf("%s", res.Inspect())
	}
	return buf.String(), nil
}

func TestProgramsAgreeAcrossEngines(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"repeat until", "create variable named c set to 3.\nrepeat until c equals 0.\nshow c.\nc is now c minus 1.\nend repeat.\nshow \"liftoff\".", "3\n2\n1\nliftoff\n"},
		{"repeat while", "create variable named t set to 0.\ncreate variable named i set to 1.\nrepeat while i is less than 6.\nt is now t plus i.\ni is now i plus 1.\nend repeat.\nshow t.", "15\n"},
		{"until with constant-true runs zero times", "repeat until 1 equals 1.\nshow \"never\".\nend repeat.\nshow \"after\".", "after\n"},
		{"while with constant-false runs zero times", "repeat while 1 equals 2.\nshow \"never\".\nend repeat.\nshow \"after\".", "after\n"},

		{"if true branch", "check if 2 is greater than 1.\nshow \"yes\".\nend check.", "yes\n"},
		{"if false skips", "check if 2 is less than 1.\nshow \"yes\".\nend check.\nshow \"done\".", "done\n"},
		{"otherwise taken", "check if false.\nshow \"a\".\notherwise.\nshow \"b\".\nend check.", "b\n"},
		{"otherwise not taken", "check if true.\nshow \"a\".\notherwise.\nshow \"b\".\nend check.", "a\n"},
		{"else-if first match wins", "create variable named x set to 5.\ncheck if x is less than 3.\nshow \"low\".\notherwise check if x is less than 10.\nshow \"mid\".\notherwise check if x is less than 100.\nshow \"high\".\notherwise.\nshow \"huge\".\nend check.", "mid\n"},
		{"else-if falls to final otherwise", "check if false.\nshow 1.\notherwise check if false.\nshow 2.\notherwise.\nshow 3.\nend check.", "3\n"},
		{"else-if with no final otherwise", "check if false.\nshow 1.\notherwise check if false.\nshow 2.\nend check.\nshow \"end\".", "end\n"},
		{"stop here closes any block", "check if true.\nshow \"in\".\nstop here.\nshow \"out\".", "in\nout\n"},
		{"nested if in loop", "create variable named i set to 0.\nrepeat until i equals 4.\ncheck if i is greater than 1.\nshow i.\nend check.\ni is now i plus 1.\nend repeat.", "2\n3\n"},

		{"precedence", "show 2 plus 3 times 4.", "14\n"},
		{"parentheses", "show (2 plus 3) times 4.", "20\n"},
		{"unary minus", "show -3 plus 5.", "2\n"},
		{"double negative", "show - -3.", "3\n"},
		{"exact division is whole", "show 6 divided by 3.", "2\n"},
		{"inexact division is decimal", "show 7 divided by 2.", "3.5\n"},
		{"floored modulo", "show -7 mod 3.", "2\n"},
		{"decimals", "show 0.1 plus 0.2 is less than 0.31.", "true\n"},
		{"decimal display keeps a point", "show 2.5 times 4.", "10.0\n"},
		{"whole equals decimal", "show 1 equals 1.0.", "true\n"},
		{"comparison chain through booleans", "show (1 is less than 2) equals true.", "true\n"},

		{"text concatenation", "show \"a\" plus \"b\".", "ab\n"},
		{"text plus number", "show \"n=\" plus 5.", "n=5\n"},
		{"number plus text", "show 5 plus \"x\".", "5x\n"},
		{"text plus boolean", "show \"ok: \" plus (1 equals 1).", "ok: true\n"},
		{"text ordering", "show \"apple\" is less than \"banana\".", "true\n"},
		{"empty text is false", "check if \"\".\nshow \"no\".\nend check.\nshow \"yes\".", "yes\n"},

		{"not", "show not false.", "true\n"},
		{"not binds looser than comparison", "show not 1 equals 2.", "true\n"},
		{"and result is boolean", "show 5 and 3.", "true\n"},
		{"or result is boolean", "show 0 or \"\".", "false\n"},
		{"is not equal to", "show 1 is not equal to 2.", "true\n"},
		{"is at least / at most", "show (3 is at least 3) and (3 is at most 3).", "true\n"},
		{"greater than or equal to spelled out", "show 4 is greater than or equal to 5.", "false\n"},
		{"cross-type equality is false", "show 1 equals \"1\".", "false\n"},
		{"nothing literal", "show nothing.", "nothing\n"},
		{"nothing equals nothing", "show nothing equals nothing.", "true\n"},
		{"and short-circuits", "show false and 1 divided by 0.", "false\n"},
		{"or short-circuits", "show true or 1 divided by 0.", "true\n"},
		{"and evaluates right when needed", "show true and 2 is greater than 1.", "true\n"},
		{"or evaluates right when needed", "show false or 2 is greater than 1.", "true\n"},
		{"short-circuit guards a variable", "create variable named d set to 0.\ncheck if d is not equal to 0 and 10 divided by d is greater than 1.\nshow \"big\".\notherwise.\nshow \"safe\".\nend check.", "safe\n"},

		{"keywords are case-insensitive", "CREATE VARIABLE named Score set to 7.\nSHOW Score.", "7\n"},
		{"flexible spacing in phrases", "create    variable   named x   set   to 4.\nshow   x   times   2.", "8\n"},
		{"comments everywhere", "# first\nshow 1. # trailing\n# last", "1\n"},
		{"filler words usable as names", "create variable named a set to 1.\ncreate variable named it set to 2.\ncreate variable named value set to 3.\nshow a plus it plus value.", "6\n"},
		{"called also works", "create variable called x set to 9.\nshow x.", "9\n"},
		{"please at statement start", "please show 5.", "5\n"},

		{"block variable fresh each iteration", "create variable named n set to 0.\nrepeat until n equals 2.\ncreate variable named sq set to n times n.\nshow sq.\nn is now n plus 1.\nend repeat.", "0\n1\n"},
		{"shadowing in an inner block", "create variable named x set to 1.\ncheck if true.\ncreate variable named x set to 99.\nshow x.\nend check.\nshow x.", "99\n1\n"},
		{"inner assignment updates outer", "create variable named x set to 1.\ncheck if true.\nx is now 2.\nend check.\nshow x.", "2\n"},
		{"unassigned variable can be assigned later", "create variable named x.\nx is now 4.\nshow x.", "4\n"},
		{"unset resets each loop iteration", "create variable named i set to 0.\nrepeat until i equals 2.\ncreate variable named y.\ny is now i.\nshow y.\ni is now i plus 1.\nend repeat.", "0\n1\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotVM, err := runVM(tc.src)
			if err != nil {
				t.Fatalf("VM error: %v", err)
			}
			if gotVM != tc.want {
				t.Errorf("VM output = %q, want %q", gotVM, tc.want)
			}
			gotEval, err := runEval(tc.src)
			if err != nil {
				t.Fatalf("Eval error: %v", err)
			}
			if gotEval != tc.want {
				t.Errorf("Eval output = %q, want %q", gotEval, tc.want)
			}
		})
	}
}

func TestProgramsThatMustFailInBothEngines(t *testing.T) {
	tests := []struct{ name, src, vmErrContains string }{
		{"assign to undeclared", "x is now 5.", "undefined variable"},
		{"redeclare in same scope", "create variable named x.\ncreate variable named x.", "already exists"},
		{"block variable not visible outside", "check if true.\ncreate variable named inner set to 1.\nend check.\nshow inner.", "undefined variable"},
		{"otherwise-branch variable not visible outside", "check if false.\nshow 1.\notherwise.\ncreate variable named inner set to 1.\nend check.\nshow inner.", "undefined variable"},
		{"variable cannot read itself", "create variable named x set to x plus 1.", "undefined variable"},
		{"unset variable cannot be read", "create variable named x.\nshow x.", "'x' has no value yet"},
		{"unset variable in arithmetic", "create variable named x.\nshow x plus 1.", "'x' has no value yet"},
		{"unset again each iteration", "create variable named i set to 0.\nrepeat until i equals 2.\ncreate variable named y.\nshow y.\ni is now i plus 1.\nend repeat.", "'y' has no value yet"},
		{"divide by zero", "show 1 divided by 0.", "division by zero"},
		{"divide by zero survives folding", "show 5 plus 1 divided by 0.", "division by zero"},
		{"decimal divide by zero", "show 1.5 divided by 0.", "division by zero"},
		{"modulo by zero", "show 5 mod 0.", "division by zero"},
		{"mixed types in minus", "show 1 minus \"a\".", "cannot subtract number and text"},
		{"cannot add nothing", "show 1 plus nothing.", "cannot add number and nothing"},
		{"ordering across types", "show 1 is less than \"a\".", "cannot compare number with text"},
		{"ordering booleans", "show true is less than false.", "cannot compare boolean with boolean"},
		{"negating text", "show -\"a\".", "cannot negate text"},
		{"integer overflow", "show 9223372036854775807 plus 1.", "number too large"},
		{"integer overflow in multiply", "show 9223372036854775807 times 2.", "number too large"},
		{"negative overflow", "show -9223372036854775807 minus 2.", "number too large"},
		{"error inside nested block", "check if true.\ncheck if true.\nshow 1 divided by 0.\nend check.\nend check.", "division by zero"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runVM(tc.src)
			if err == nil {
				t.Fatalf("VM: expected an error, got none (output %q)", out)
			}
			if !strings.Contains(err.Error(), tc.vmErrContains) {
				t.Errorf("VM error %q does not contain %q", err, tc.vmErrContains)
			}
			if _, err := runEval(tc.src); err == nil {
				t.Errorf("Eval: expected an error, got none")
			}
		})
	}
}
func TestOutputBeforeRuntimeError(t *testing.T) {
	src := "show 1.\nshow 2.\nshow 1 divided by 0.\nshow 3."
	vmOut, vmErr := runVM(src)
	evOut, evErr := runEval(src)
	if vmErr == nil || evErr == nil {
		t.Fatal("expected both to fail")
	}
	if vmOut != "1\n2\n" || evOut != "1\n2\n" {
		t.Errorf("VM %q, Eval %q; want \"1\\n2\\n\" from both", vmOut, evOut)
	}
}

func TestExamplesMatchGoldenOutput(t *testing.T) {
	files, err := filepath.Glob("../../examples/*.eng")
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples found: %v", err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".eng")
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(strings.TrimSuffix(f, ".eng") + ".out")
			if err != nil {
				t.Fatalf("missing golden file: %v", err)
			}
			gotVM, err := runVM(string(src))
			if err != nil {
				t.Fatalf("VM: %v", err)
			}
			if gotVM != string(want) {
				t.Errorf("VM output:\n%s\nwant:\n%s", gotVM, want)
			}
			gotEval, err := runEval(string(src))
			if err != nil {
				t.Fatalf("Eval: %v", err)
			}
			if gotEval != string(want) {
				t.Errorf("Eval output:\n%s\nwant:\n%s", gotEval, want)
			}
		})
	}
}

func TestErrorsCarryPositions(t *testing.T) {
	_, err := pipeline.CompileSource("create variable named x set to 1.\nshow y.")
	if err == nil || !strings.Contains(err.Error(), "line 2:6") {
		t.Errorf("want position line 2:6, got %v", err)
	}
	_, err = pipeline.CompileSource("create variable named x.\n\ncreate variable named x.")
	if err == nil || !strings.Contains(err.Error(), "line 3:1") {
		t.Errorf("want position line 3:1, got %v", err)
	}
	_, err = pipeline.CompileSource("show 1.\nshow .")
	if err == nil || !strings.Contains(err.Error(), "line 2:6") {
		t.Errorf("want position line 2:6, got %v", err)
	}
}

func TestLargeProgramCompilesWithWideOperands(t *testing.T) {
	src := strings.Repeat("show 1.\n", 70000)
	bc, err := pipeline.CompileSource(src)
	if err != nil {
		t.Fatalf("expected large program to compile, got %v", err)
	}
	if len(bc.Constants) != 1 {
		t.Errorf("expected 1 deduplicated constant, got %d", len(bc.Constants))
	}
}

func TestDeeplyNestedBlocksCompileAndRun(t *testing.T) {
	const depth = 200
	src := strings.Repeat("check if true.\n", depth) + "show \"deep\".\n" + strings.Repeat("end check.\n", depth)
	out, err := runVM(src)
	if err != nil || out != "deep\n" {
		t.Errorf("out %q err %v", out, err)
	}
}

func TestVMRecoversAfterRuntimeError(t *testing.T) {
	bad, err := pipeline.CompileSource("show 5 plus 1 divided by 0.")
	if err != nil {
		t.Fatal(err)
	}
	machine := vm.New(bad)
	var out bytes.Buffer
	machine.Out = &out
	if err := machine.Run(); err == nil {
		t.Fatal("expected runtime error")
	}
	if machine.StackDepth() == 0 {
		t.Log("note: stack happened to be empty after the error")
	}

	good, err := pipeline.CompileSource("show 1.")
	if err != nil {
		t.Fatal(err)
	}
	machine.LoadProgram(good)
	if err := machine.Run(); err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if out.String() != "1\n" || machine.StackDepth() != 0 {
		t.Errorf("output %q, depth %d; want \"1\\n\" and depth 0", out.String(), machine.StackDepth())
	}
}

func TestStepLimitStopsInfiniteLoops(t *testing.T) {
	var buf bytes.Buffer
	err := pipeline.RunSourceWithLimit("repeat while true.\nend repeat.", &buf, 10000)
	if err == nil || !strings.Contains(err.Error(), "10000 steps") {
		t.Errorf("expected a step-limit error, got %v", err)
	}
	buf.Reset()
	if err := pipeline.RunSourceWithLimit("show 1.", &buf, 10000); err != nil || buf.String() != "1\n" {
		t.Errorf("out %q err %v", buf.String(), err)
	}
}

func parseOptimized(t *testing.T, src string) string {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors) > 0 {
		t.Fatal(p.Errors)
	}
	return optimizer.New().Optimize(prog).String()
}

func TestOptimizerFolds(t *testing.T) {
	tests := []struct{ src, want string }{
		{"show 2 plus 3 times 4.", "show 14."},
		{"show -5.", "show -5."},
		{"show 10 minus -5.", "show 15."},
		{"show 7 divided by 2.", "show 3.5."},
		{"show 6 divided by 3.", "show 2."},
		{"show 1 is less than 2.", "show true."},
		{"show 3 is at least 4.", "show false."},
		{"show 1 plus 2.5.", "show 3.5."},
		{"show (1 plus 2) times 3.", "show 9."},
		{"x is now 2 times 3.", "x is now 6."},
		{"show x plus 1.", "show (x + 1)."},
		{"show 1 divided by 0.", "show (1 / 0)."},
		{"show 9223372036854775807 plus 1.", "show (9223372036854775807 + 1)."},
		{"show \"a\" plus \"b\".", "show (\"a\" + \"b\")."},
		{"show 1 plus \"b\".", "show (1 + \"b\")."},
	}
	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			if got := parseOptimized(t, tc.src); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestOptimizerKeepsDeclarationsInDeadBranches(t *testing.T) {
	out, err := runVM("check if 0.\ncreate variable named inner set to 1.\nend check.\nshow \"ok\".")
	if err != nil || out != "ok\n" {
		t.Errorf("out %q err %v", out, err)
	}
}

func TestREPLSession(t *testing.T) {
	input := strings.Join([]string{
		"create variable named n set to 2.",
		"repeat until n equals 0.",
		"show n.",
		"n is now n minus 1.",
		"end repeat.",
		"show n plus 100.",
		"x is now 1.",
		"show 1 divided by 0.",
		"create variable named x.",
		"show x.",
		"x is now 7.",
		"show x.",
		"check if true.",
		"cancel",
		"show 42.",
		"exit",
	}, "\n") + "\n"
	var out bytes.Buffer
	repl.Start(strings.NewReader(input), &out)
	got := out.String()
	for _, want := range []string{
		"2\n1\n",
		"100\n",
		"Compile Error: line 1:1: undefined variable 'x'",
		"runtime error: division by zero",
		"runtime error: 'x' has no value yet",
		"7\n",
		"42\n",
		"Goodbye!",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("REPL output missing %q\n--- output ---\n%s", want, got)
		}
	}
}

func TestREPLFunctions(t *testing.T) {
	input := strings.Join([]string{
		"define double with n.",
		"give back n times 2.",
		"end define.",
		"show call double with 21.",
		"define bad with x.",
		"show nope.",
		"end define.",
		"call bad with 1.",
		"create variable named total set to 5.",
		"define uses_total.",
		"give back total.",
		"end define.",
		"show call uses_total.",
		"total is now 6.",
		"show call uses_total.",
		"define boom.",
		"give back 1 divided by 0.",
		"end define.",
		"call boom.",
		"define double.",
		"end define.",
		"show call double with 4.",
		"define half with n.",
		"give back n divided by 2.",
		"cancel",
		"show 99.",
		"exit",
	}, "\n") + "\n"
	var out bytes.Buffer
	repl.Start(strings.NewReader(input), &out)
	got := out.String()
	for _, want := range []string{
		"42\n",
		"Compile Error: line 2:6: undefined variable 'nope'",
		"Compile Error: line 1:1: undefined function 'bad'",
		"5\n",
		"6\n",
		"runtime error: division by zero is prohibited",
		"line 2, in boom",
		"line 1, in the main program",
		"Compile Error: line 1:1: a function named 'double' already exists",
		"8\n",
		"99\n",
		"Goodbye!",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("REPL output missing %q\n--- output ---\n%s", want, got)
		}
	}
}

func TestREPLReportsMismatchedBlocksImmediately(t *testing.T) {
	input := "define f.\ncheck if true.\nend define.\nshow 1.\nexit\n"
	var out bytes.Buffer
	repl.Start(strings.NewReader(input), &out)
	got := out.String()
	if !strings.Contains(got, "Syntax Error: line 3:1: expected 'end check'") || !strings.Contains(got, "1\n") ||
		strings.Count(got, "Syntax Error") != 1 {
		t.Errorf("unexpected REPL output:\n%s", got)
	}
}

func TestOptimizeNilAndEvalDefaults(t *testing.T) {
	if optimizer.New().Optimize(nil) != nil {
		t.Error("Optimize(nil) should be nil")
	}
	env := eval.NewEnvironment()
	if env.Writer() != os.Stdout {
		t.Error("the default output should be stdout")
	}
	rv := &eval.ReturnValue{Value: nil}
	_ = rv.Type()
	if (&eval.Error{Message: "m"}).Type() != "ERROR" || (&eval.Error{Message: "m"}).Inspect() != "ERROR: m" {
		t.Error("eval.Error")
	}
}

func FuzzRunSource(f *testing.F) {
	files, _ := filepath.Glob("../../examples/*.eng")
	for _, file := range files {
		if src, err := os.ReadFile(file); err == nil {
			f.Add(string(src))
		}
	}
	for _, seed := range []string{
		"", "show 1.", "define f with a and b.\ngive back a.\nend define.\nshow call f with 1 and 2.",
		"((((", "call", "define", "give back", "end define.", "otherwise check if",
		"repeat until false.\nend repeat.", "show 9223372036854775807 plus 1.",
		"create variable named x.\nshow x.", "show \"unterminated", "# only a comment",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		var buf bytes.Buffer
		_ = pipeline.RunSourceWithLimit(src, &buf, 200_000)
	})
}
