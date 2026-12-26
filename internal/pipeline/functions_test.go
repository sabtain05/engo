package pipeline_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/vm"
)

func TestFunctionsAgreeAcrossEngines(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"add", `
define add with a and b.
    give back a plus b.
end define.
show call add with 2 and 3.`, "5\n"},

		{"no arguments, call as statement, implicit nothing", `
define greet.
    show "hi".
end define.
call greet.
show call greet.`, "hi\nhi\nnothing\n"},

		{"bare give back gives nothing", `
define f.
    give back.
end define.
show call f.`, "nothing\n"},

		{"empty function body", `
define noop.
end define.
show call noop.`, "nothing\n"},

		{"factorial recursion", `
define factorial with n.
    check if n is at most 1.
        give back 1.
    end check.
    give back n times call factorial with n minus 1.
end define.
show call factorial with 10.`, "3628800\n"},

		{"fibonacci, doubly recursive", `
define fib with n.
    check if n is less than 2.
        give back n.
    end check.
    give back (call fib with n minus 1) plus (call fib with n minus 2).
end define.
show call fib with 15.`, "610\n"},

		{"gcd with mod and two arguments", `
define gcd with a and b.
    check if b equals 0.
        give back a.
    end check.
    give back call gcd with b and a mod b.
end define.
show call gcd with 48 and 18.`, "6\n"},

		{"call before definition, mutual recursion", `
show call is_even with 10.
show call is_odd with 7.
define is_even with n.
    check if n equals 0.
        give back true.
    end check.
    give back call is_odd with n minus 1.
end define.
define is_odd with n.
    check if n equals 0.
        give back false.
    end check.
    give back call is_even with n minus 1.
end define.`, "true\ntrue\n"},

		{"functions read and assign globals declared above them", `
create variable named counter set to 0.
define bump.
    counter is now counter plus 1.
    give back counter.
end define.
call bump.
call bump.
show call bump.
show counter.`, "3\n3\n"},

		{"arguments are evaluated left to right", `
create variable named n set to 0.
define next.
    n is now n plus 1.
    give back n.
end define.
define pair with a and b.
    give back a times 10 plus b.
end define.
show call pair with (call next) and (call next).`, "12\n"},

		{"parameters shadow globals and locals do not leak", `
create variable named x set to "global".
define f with x.
    create variable named y set to x plus "!".
    give back y.
end define.
show call f with "local".
show x.`, "local!\nglobal\n"},

		{"early give back from inside a loop", `
define first_multiple with k and limit.
    create variable named i set to 1.
    repeat while i is at most limit.
        check if i mod k equals 0 and i is greater than 10.
            give back i.
        end check.
        i is now i plus 1.
    end repeat.
    give back nothing.
end define.
show call first_multiple with 7 and 100.
show call first_multiple with 7 and 12.`, "14\nnothing\n"},

		{"give back from nested blocks", `
define classify with n.
    check if n is less than 0.
        give back "negative".
    otherwise check if n equals 0.
        give back "zero".
    otherwise.
        repeat while true.
            give back "positive".
        end repeat.
    end check.
end define.
show call classify with -5.
show call classify with 0.
show call classify with 9.`, "negative\nzero\npositive\n"},

		{"block locals, then the same name at function level", `
define f.
    check if true.
        create variable named inner set to 1.
    end check.
    create variable named inner set to 2.
    give back inner.
end define.
show call f.`, "2\n"},

		{"unassigned local can be assigned later", `
define f.
    create variable named x.
    x is now 7.
    give back x.
end define.
show call f.`, "7\n"},

		{"each call gets fresh locals", `
define f with n.
    create variable named acc set to n times 2.
    give back acc.
end define.
show (call f with 1) plus (call f with 10).`, "22\n"},

		{"function and variable may share a name", `
create variable named f set to 1.
define f.
    give back 2.
end define.
show f plus call f.`, "3\n"},

		{"function result drives control flow", `
define positive with n.
    give back n is greater than 0.
end define.
check if call positive with 5.
    show "yes".
end check.
check if not call positive with -5.
    show "no".
end check.`, "yes\nno\n"},

		{"text functions", `
define greet with name.
    give back "Hello, " plus name plus "!".
end define.
show call greet with "Engo".`, "Hello, Engo!\n"},

		{"calls inside conditions of loops", `
define small with n.
    give back n is less than 3.
end define.
create variable named i set to 0.
repeat while call small with i.
    show i.
    i is now i plus 1.
end repeat.`, "0\n1\n2\n"},

		{"deep but legal recursion", `
define sum_to with n.
    check if n equals 0.
        give back 0.
    end check.
    give back n plus call sum_to with n minus 1.
end define.
show call sum_to with 5000.`, "12502500\n"},

		{"function used by another function and by a loop", `
define square with n.
    give back n times n.
end define.
define sum_of_squares with limit.
    create variable named total set to 0.
    create variable named i set to 1.
    repeat while i is at most limit.
        total is now total plus call square with i.
        i is now i plus 1.
    end repeat.
    give back total.
end define.
show call sum_of_squares with 10.`, "385\n"},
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

func TestFunctionProgramsThatMustFailInBothEngines(t *testing.T) {
	tests := []struct{ name, src, vmErrContains string }{
		{"too many arguments", "define f with a.\ngive back a.\nend define.\nshow call f with 1 and 2.", "takes 1 value (a) but was given 2"},
		{"too few arguments", "define f with a and b.\ngive back a.\nend define.\nshow call f with 1.", "takes 2 values (a, b) but was given 1"},
		{"arguments to a no-argument function", "define f.\nend define.\nshow call f with 1.", "takes no values but was given 1"},
		{"undefined function", "show call nope.", "undefined function 'nope'"},
		{"duplicate function", "define f.\nend define.\ndefine f.\nend define.", "already exists"},
		{"undeclared name inside a function", "define f.\ngive back y.\nend define.\nshow call f.", "undefined variable 'y'"},
		{"unset variable passed as an argument", "create variable named x.\ndefine f with a.\ngive back a.\nend define.\nshow call f with x.", "'x' has no value yet"},
		{"redeclaring a parameter", "define f with a.\ncreate variable named a.\nend define.\nshow call f with 1.", "already exists"},
		{"unset local read", "define f.\ncreate variable named x.\ngive back x.\nend define.\nshow call f.", "'x' has no value yet"},
		{"runtime error inside a function", "define f.\ngive back 1 divided by 0.\nend define.\nshow call f.", "division by zero"},
		{"infinite recursion", "define f.\ngive back call f.\nend define.\nshow call f.", "too many nested calls"},
		{"infinite recursion with arguments", "define f with n.\ngive back call f with n plus 1.\nend define.\nshow call f with 0.", "too many nested calls"},
		{"function name used as a variable", "define f.\nend define.\nshow f.", "is a function, not a variable"},
		{"function sees only the top level, not the caller's locals", "define g.\ngive back secret.\nend define.\ndefine f.\ncreate variable named secret set to 1.\ngive back call g.\nend define.\nshow call f.", "undefined variable 'secret'"},
		{"block variable is not visible to functions", "check if true.\ncreate variable named inner set to 1.\nend check.\ndefine f.\ngive back inner.\nend define.\nshow call f.", "undefined variable 'inner'"},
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

func TestMisplacedFunctionSyntaxFailsInBothEngines(t *testing.T) {
	for _, src := range []string{
		"give back 1.",
		"repeat while true.\ndefine f.\nend define.\nend repeat.",
		"define f.\ndefine g.\nend define.\nend define.",
	} {
		if _, err := runVM(src); err == nil {
			t.Errorf("VM accepted %q", src)
		}
		if _, err := runEval(src); err == nil {
			t.Errorf("Eval accepted %q", src)
		}
	}
}

func TestFunctionCannotUseGlobalDeclaredBelowIt(t *testing.T) {
	src := "define f.\ngive back later.\nend define.\ncreate variable named later set to 1.\nshow call f."
	_, err := runVM(src)
	if err == nil || !strings.Contains(err.Error(), "undefined variable 'later'") {
		t.Errorf("got %v", err)
	}
	src = "create variable named later.\ndefine f.\ngive back later.\nend define.\nshow call f."
	_, err = runVM(src)
	if err == nil || !strings.Contains(err.Error(), "'later' has no value yet") {
		t.Errorf("got %v", err)
	}
}

func TestRuntimeErrorsCarryAStackTrace(t *testing.T) {
	src := `define divide with a and b.
    give back a divided by b.
end define.
define wrapper with n.
    give back call divide with 10 and n.
end define.
show "start".
show call wrapper with 0.`
	out, err := runVM(src)
	if out != "start\n" {
		t.Errorf("output before the error = %q", out)
	}
	var re *vm.RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("want a *vm.RuntimeError, got %T: %v", err, err)
	}
	if !strings.Contains(re.Message, "division by zero") {
		t.Errorf("message = %q", re.Message)
	}
	want := []vm.TraceEntry{{Function: "divide", Line: 2}, {Function: "wrapper", Line: 5}, {Function: "", Line: 8}}
	if len(re.Trace) != len(want) {
		t.Fatalf("trace = %+v, want %+v", re.Trace, want)
	}
	for i, w := range want {
		if re.Trace[i] != w {
			t.Errorf("trace[%d] = %+v, want %+v", i, re.Trace[i], w)
		}
	}
	text := err.Error()
	for _, s := range []string{"runtime error: division by zero", "line 2, in divide", "line 5, in wrapper", "line 8, in the main program"} {
		if !strings.Contains(text, s) {
			t.Errorf("error text missing %q:\n%s", s, text)
		}
	}
}

func TestRuntimeErrorLineNumbersAtTopLevel(t *testing.T) {
	_, err := runVM("show 1.\n\n# a comment\ncheck if true.\n    show 2 divided by 0.\nend check.")
	var re *vm.RuntimeError
	if !errors.As(err, &re) || len(re.Trace) != 1 || re.Trace[0].Line != 5 {
		t.Errorf("want one trace entry at line 5, got %+v (%v)", re, err)
	}
}

func TestRuntimeTraceReportsDirectAndNestedImportSources(t *testing.T) {
	dir := t.TempDir()
	leafPath := filepath.Join(dir, "leaf.eng")
	outerPath := filepath.Join(dir, "outer.eng")
	if err := os.WriteFile(leafPath, []byte("define fail.\n    show 1 divided by 0.\nend define.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outerPath, []byte("use \"leaf.eng\".\ndefine run.\n    call fail.\nend define.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		src  string
		want []vm.TraceEntry
	}{
		{
			name: "direct import",
			src:  "use \"leaf.eng\".\ncall fail.",
			want: []vm.TraceEntry{
				{Function: "fail", File: leafPath, Line: 2},
				{Line: 2},
			},
		},
		{
			name: "nested import",
			src:  "use \"outer.eng\".\ncall run.",
			want: []vm.TraceEntry{
				{Function: "fail", File: leafPath, Line: 2},
				{Function: "run", File: outerPath, Line: 3},
				{Line: 2},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bc, err := pipeline.CompileSourceWithBaseDir(tc.src, dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(bc.SourceTable) != len(tc.want) {
				t.Errorf("source table has %d entries, want %d", len(bc.SourceTable), len(tc.want))
			}
			for _, fn := range bc.Functions {
				if len(fn.Sources) != 1 {
					t.Errorf("function %q source map has %d entries, want one per source region", fn.Name, len(fn.Sources))
				}
			}
			err = vm.New(bc).Run()
			var re *vm.RuntimeError
			if !errors.As(err, &re) {
				t.Fatalf("want *vm.RuntimeError, got %T: %v", err, err)
			}
			if len(re.Trace) != len(tc.want) {
				t.Fatalf("trace = %+v, want %+v", re.Trace, tc.want)
			}
			for i, want := range tc.want {
				if re.Trace[i] != want {
					t.Errorf("trace[%d] = %+v, want %+v", i, re.Trace[i], want)
				}
			}
			for _, want := range tc.want {
				if want.File != "" && !strings.Contains(err.Error(), "file "+want.File+", line "+strconv.Itoa(want.Line)) {
					t.Errorf("error text does not report source path and line %d:\n%s", want.Line, err)
				}
			}
		})
	}
}

func TestStackTraceForRunawayRecursionIsShortened(t *testing.T) {
	_, err := runVM("define f with n.\ngive back call f with n plus 1.\nend define.\nshow call f with 0.")
	if err == nil {
		t.Fatal("expected an error")
	}
	var re *vm.RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("want *vm.RuntimeError, got %T", err)
	}
	if len(re.Trace) != vm.MaxFrames {
		t.Errorf("trace has %d entries, want %d", len(re.Trace), vm.MaxFrames)
	}
	text := err.Error()
	if strings.Count(text, "\n") > 20 {
		t.Errorf("trace not shortened: %d lines", strings.Count(text, "\n"))
	}
	if !strings.Contains(text, "more calls") || !strings.Contains(text, "in the main program") {
		t.Errorf("shortened trace should keep the ends:\n%s", text)
	}
}

func TestStepLimitAppliesInsideFunctions(t *testing.T) {
	var buf bytes.Buffer
	err := pipeline.RunSourceWithLimit("define spin.\nrepeat while true.\nend repeat.\nend define.\ncall spin.", &buf, 5000)
	if err == nil || !strings.Contains(err.Error(), "5000 steps") || !strings.Contains(err.Error(), "in spin") {
		t.Errorf("got %v", err)
	}
}

func TestRunSourceWithoutLimit(t *testing.T) {
	var buf bytes.Buffer
	if err := pipeline.RunSource("define f.\ngive back 41 plus 1.\nend define.\nshow call f.", &buf); err != nil || buf.String() != "42\n" {
		t.Errorf("out %q err %v", buf.String(), err)
	}
	buf.Reset()
	if err := pipeline.RunSource("show 1 divided by 0.", &buf); err == nil {
		t.Error("expected an error")
	}
}

func TestCompileErrorsInFunctionsHavePositions(t *testing.T) {
	_, err := pipeline.CompileSource("define f with a.\n    show a.\n    show missing.\nend define.")
	if err == nil || !strings.Contains(err.Error(), "line 3:10") {
		t.Errorf("want position line 3:10, got %v", err)
	}
	_, err = pipeline.CompileSource("define f with a.\nend define.\nshow call f.")
	if err == nil || !strings.Contains(err.Error(), "line 3:6") {
		t.Errorf("want position line 3:6, got %v", err)
	}
}

func TestOptimizerFoldsInsideFunctions(t *testing.T) {
	if got := parseOptimized(t, "define f.\ngive back 2 times 3.\nend define.\nshow call f with 1 plus 1.\nshow call f with 4 minus 1."); !strings.Contains(got, "give back 6.") ||
		!strings.Contains(got, "(call f with 2)") || !strings.Contains(got, "(call f with 3)") {
		t.Errorf("not folded: %s", got)
	}
}

func TestCallStatementsLeaveTheStackBalanced(t *testing.T) {
	src := `define f with n.
    give back n.
end define.
create variable named i set to 0.
repeat until i equals 70000.
    call f with i.
    i is now i plus 1.
end repeat.
show i.`
	out, err := runVM(src)
	if err != nil || out != "70000\n" {
		t.Errorf("out %q err %v", out, err)
	}

	bc, err := pipeline.CompileSource("define f.\nend define.\ncall f.\ncall f.")
	if err != nil {
		t.Fatal(err)
	}
	machine := vm.New(bc)
	machine.Out = &bytes.Buffer{}
	if err := machine.Run(); err != nil || machine.StackDepth() != 0 {
		t.Errorf("stack depth after run = %d, err %v", machine.StackDepth(), err)
	}
}

func TestReturnReleasesLocals(t *testing.T) {
	src := `define burn with n.
    create variable named a set to n.
    create variable named b set to n.
    create variable named c set to n.
    give back a plus b plus c.
end define.
create variable named i set to 0.
create variable named total set to 0.
repeat until i equals 30000.
    total is now total plus call burn with 1.
    i is now i plus 1.
end repeat.
show total.`
	out, err := runVM(src)
	if err != nil || out != "90000\n" {
		t.Errorf("out %q err %v", out, err)
	}
}

func TestUnassignedLocalsResetOnEveryLoopIteration(t *testing.T) {
	src := `define f.
    create variable named i set to 0.
    repeat until i equals 3.
        create variable named y.
        check if i equals 1.
            show y.
        end check.
        y is now i.
        i is now i plus 1.
    end repeat.
end define.
call f.`
	if _, err := runVM(src); err == nil || !strings.Contains(err.Error(), "'y' has no value yet") {
		t.Errorf("VM: got %v", err)
	}
	if _, err := runEval(src); err == nil {
		t.Error("Eval: expected an error")
	}
}

func TestArgumentOrderMatters(t *testing.T) {
	src := "define sub with a and b.\ngive back a minus b.\nend define.\nshow call sub with 10 and 3.\nshow call sub with 3 and 10."
	out, err := runVM(src)
	if err != nil || out != "7\n-7\n" {
		t.Errorf("VM out %q err %v", out, err)
	}
	if out, err = runEval(src); err != nil || out != "7\n-7\n" {
		t.Errorf("Eval out %q err %v", out, err)
	}
}
