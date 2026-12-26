package eval_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/eval"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/vm"
)

func runEval(t *testing.T, src, stdin string) (string, *eval.Error) {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors) > 0 {
		t.Fatalf("unexpected parse errors: %v", p.Errors)
	}
	env := eval.NewEnvironment()
	var out bytes.Buffer
	env.Out = &out
	env.In = strings.NewReader(stdin)
	res := eval.Eval(prog, env)
	if eval.IsError(res) {
		return out.String(), res.(*eval.Error)
	}
	return out.String(), nil
}

func TestEvalMatchesVMParity(t *testing.T) {
	tests := []struct {
		name  string
		src   string
		stdin string
		want  string
	}{
		{
			name: "arithmetic and short-circuit logic",
			src: `show 2 plus 3 times 4.
show false and (10 divided by 0).
show true or (10 divided by 0).
show not false.
`,
			want: "14\nfalse\ntrue\ntrue\n",
		},
		{
			name: "recursion and control flow",
			src: `define fib with n.
    check if n is at most 1.
        give back n.
    end check.
    give back (call fib with n minus 1) plus (call fib with n minus 2).
end define.
show call fib with 7.
`,
			want: "13\n",
		},
		{
			name: "loops, collections, and index assignment",
			src: `create variable named items set to [1, 2, 3].
items[1] is now 20.
create variable named total set to 0.
for each x in items.
    total is now total plus x.
end each.
show total.
create variable named m set to {"b": 2, "a": 1}.
m["c"] is now 3.
for each k in m.
    show k plus "=" plus call to_text with m[k].
end each.
`,
			want: "24\na=1\nb=2\nc=3\n",
		},
		{
			name: "try on error and raise",
			src: `try.
    show 10 divided by 0.
on error as err.
    show "caught: " plus err.
end try.
try.
    raise "boom".
on error as msg.
    show msg.
end try.
`,
			want: "caught: division by zero is prohibited\nboom\n",
		},
		{
			name: "ask and sys.read_line read from env.In",
			src: `create variable named a set to ask "First: ".
create variable named b set to call sys.read_line.
show a plus "-" plus b.
`,
			stdin: "alpha\nbeta\n",
			want:  "First: alpha-beta\n",
		},
		{
			name: "return from inside try block",
			src: `define safe_val.
    try.
        give back 42.
    on error as err.
        give back 0.
    end try.
end define.
show call safe_val.
`,
			want: "42\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evalOut, evalErr := runEval(t, tc.src, tc.stdin)
			if evalErr != nil {
				t.Fatalf("eval returned error: %s", evalErr.Message)
			}
			if evalOut != tc.want {
				t.Fatalf("eval output = %q, want %q", evalOut, tc.want)
			}

			var vmOut bytes.Buffer
			if err := pipeline.RunSourceWithLimits(tc.src, ".", strings.NewReader(tc.stdin), &vmOut, vm.Limits{}); err != nil {
				t.Fatalf("VM returned error: %v", err)
			}
			if evalOut != vmOut.String() {
				t.Fatalf("eval/VM mismatch:\neval: %q\nVM:   %q", evalOut, vmOut.String())
			}
		})
	}
}

func TestEvalErrorCases(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantSub string
	}{
		{name: "uninitialized variable", src: "create variable named x.\nshow x.", wantSub: "has no value yet"},
		{name: "undefined variable", src: "show missing.", wantSub: "undefined variable"},
		{name: "duplicate variable", src: "create variable named x set to 1.\ncreate variable named x set to 2.", wantSub: "already exists"},
		{name: "redefine builtin", src: "define length with x.\ngive back x.\nend define.", wantSub: "built-in function"},
		{name: "duplicate function", src: "define f.\nend define.\ndefine f.\nend define.", wantSub: "already exists"},
		{name: "wrong arity", src: "define f with a.\ngive back a.\nend define.\nshow call f.", wantSub: "takes 1 values but was given 0"},
		{name: "undefined function", src: "show call nope.", wantSub: "undefined function"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runEval(t, tc.src, "")
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Message, tc.wantSub) {
				t.Fatalf("error = %q, want substring %q", err.Message, tc.wantSub)
			}
		})
	}

	t.Run("direct AST top-level give back", func(t *testing.T) {
		prog := &ast.Program{
			Statements: []ast.Statement{
				&ast.GiveBackStatement{Value: &ast.IntegerLiteral{Value: 1}},
			},
		}
		res := eval.Eval(prog, eval.NewEnvironment())
		if !eval.IsError(res) || !strings.Contains(res.(*eval.Error).Message, "only be used inside a function") {
			t.Fatalf("expected top-level give back error, got %#v", res)
		}
	})
}
