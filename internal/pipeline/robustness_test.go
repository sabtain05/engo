package pipeline_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/vm"
)

func TestTryOnErrorAgreesAcrossEngines(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "catch division by zero with error variable",
			src: `try.
show "before".
show 1 divided by 0.
show "never".
on error as err.
show "caught: " plus err.
end try.
show "after".`,
			want: "before\ncaught: division by zero is prohibited\nafter\n",
		},
		{
			name: "catch without error variable",
			src: `try.
create variable named a set to [1].
show a[5].
on error.
show "recovered".
end try.`,
			want: "recovered\n",
		},
		{
			name: "no error skips handler",
			src: `try.
show "ok".
on error as err.
show err.
end try.
show "done".`,
			want: "ok\ndone\n",
		},
		{
			name: "raise custom error",
			src: `try.
raise "bad input".
on error as msg.
show "got: " plus msg.
end try.`,
			want: "got: bad input\n",
		},
		{
			name: "catch error thrown across function calls",
			src: `define inner with n.
check if n is less than 0.
raise "negative value".
end check.
give back n times 2.
end define.
define outer with n.
give back call inner with n.
end define.
try.
show call outer with -5.
on error as err.
show "handled: " plus err.
end try.
show call outer with 6.`,
			want: "handled: negative value\n12\n",
		},
		{
			name: "nested try blocks",
			src: `try.
try.
raise "inner".
on error as e.
show "inner caught: " plus e.
raise "rethrown".
end try.
on error as e2.
show "outer caught: " plus e2.
end try.`,
			want: "inner caught: inner\nouter caught: rethrown\n",
		},
		{
			name: "give back inside try cleans up handler",
			src: `define safe_get with list and idx.
try.
give back list[idx].
on error.
give back -1.
end try.
end define.
show call safe_get with [10, 20] and 1.
show call safe_get with [10, 20] and 9.`,
			want: "20\n-1\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotVM, err := runVMWithIO(tc.src, ".", "")
			if err != nil {
				t.Fatalf("VM error: %v", err)
			}
			if gotVM != tc.want {
				t.Errorf("VM output = %q, want %q", gotVM, tc.want)
			}
			gotEval, err := runEvalWithIO(tc.src, ".", "")
			if err != nil {
				t.Fatalf("Eval error: %v", err)
			}
			if gotEval != tc.want {
				t.Errorf("Eval output = %q, want %q", gotEval, tc.want)
			}
		})
	}
}

func TestConstantDeduplicationAndWideOperands(t *testing.T) {
	src := strings.Repeat("show 1.\n", 20000)
	bc, err := pipeline.CompileSource(src)
	if err != nil {
		t.Fatalf("CompileSource failed: %v", err)
	}
	if len(bc.Constants) != 1 {
		t.Errorf("expected 1 deduplicated constant, got %d", len(bc.Constants))
	}
	if len(bc.Instructions) <= 65535 {
		t.Errorf("expected instruction length > 65535, got %d", len(bc.Instructions))
	}

	jumpSrc := "check if false.\n" + strings.Repeat("show 1.\n", 15000) + "end check.\nshow \"ok\"."
	out, err := runVM(jumpSrc)
	if err != nil || out != "ok\n" {
		t.Errorf("wide jump out %q err %v", out, err)
	}
}

func TestSandboxLimitsCannotBeBypassedByTry(t *testing.T) {
	stepSrc := `try.
repeat while true.
end repeat.
on error.
show "escaped".
end try.`
	var out bytes.Buffer
	err := pipeline.RunSourceWithLimits(stepSrc, ".", strings.NewReader(""), &out, vm.Limits{MaxSteps: 5000})
	if err == nil || !strings.Contains(err.Error(), "5000 steps") {
		t.Errorf("step limit: out %q err %v", out.String(), err)
	}

	out.Reset()
	err = pipeline.RunSourceWithLimits(stepSrc, ".", strings.NewReader(""), &out, vm.Limits{Timeout: 20 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "time limit") {
		t.Errorf("timeout limit: out %q err %v", out.String(), err)
	}

	colSrc := `try.
create variable named a set to [1, 2, 3, 4].
on error.
show "escaped".
end try.`
	out.Reset()
	err = pipeline.RunSourceWithLimits(colSrc, ".", strings.NewReader(""), &out, vm.Limits{MaxCollectionSize: 3})
	if err == nil || !strings.Contains(err.Error(), "sandbox limit") {
		t.Errorf("collection limit: out %q err %v", out.String(), err)
	}
}

func TestTryLeavesStackBalanced(t *testing.T) {
	bc, err := pipeline.CompileSource("try.\nraise \"oops\".\non error.\nshow \"ok\".\nend try.")
	if err != nil {
		t.Fatal(err)
	}
	machine := vm.New(bc)
	var out bytes.Buffer
	machine.Out = &out
	if err := machine.Run(); err != nil || out.String() != "ok\n" || machine.StackDepth() != 0 {
		t.Errorf("out %q depth %d err %v", out.String(), machine.StackDepth(), err)
	}
}
