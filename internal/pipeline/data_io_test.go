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
	"github.com/sabtain05/engo/internal/loader"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/vm"
)

func runVMWithIO(src, baseDir, stdin string) (string, error) {
	var buf bytes.Buffer
	err := pipeline.RunSourceWithOptions(src, baseDir, strings.NewReader(stdin), &buf, testStepLimit)
	return buf.String(), err
}

func runEvalWithIO(src, baseDir, stdin string) (string, error) {
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	if len(p.Errors) > 0 {
		return "", &pipeline.SyntaxErrors{Messages: p.Errors}
	}
	resolved, err := loader.Resolve(program, baseDir)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	env := eval.NewEnvironment()
	env.In = strings.NewReader(stdin)
	env.Out = &buf
	res := eval.Eval(resolved, env)
	if eval.IsError(res) {
		return buf.String(), fmt.Errorf("%s", res.Inspect())
	}
	return buf.String(), nil
}

func TestM4FeaturesAgreeAcrossEngines(t *testing.T) {
	tests := []struct {
		name  string
		src   string
		stdin string
		want  string
	}{
		{
			name: "list literal indexing and mutation",
			src: `create variable named nums set to [10, 20, 30].
show nums.
show nums[0].
show nums[2].
nums[1] is now 99.
show nums.
call push with nums and 40.
show call length with nums.
show call pop with nums.
show nums.`,
			want: "[10, 20, 30]\n10\n30\n[10, 99, 30]\n4\n40\n[10, 99, 30]\n",
		},
		{
			name: "list concatenation equality and truthiness",
			src: `create variable named a set to [1, 2].
create variable named b set to [3, 4].
create variable named c set to a plus b.
show c.
show c equals [1, 2, 3, 4].
show [] equals [].
check if [].
show "bad".
otherwise.
show "empty is false".
end check.
check if a.
show "non-empty is true".
end check.`,
			want: "[1, 2, 3, 4]\ntrue\ntrue\nempty is false\nnon-empty is true\n",
		},
		{
			name: "nested list index assignment",
			src: `create variable named grid set to [[1, 2], [3, 4]].
grid[1][0] is now 99.
show grid.`,
			want: "[[1, 2], [99, 4]]\n",
		},
		{
			name: "map literal lookup mutation and helpers",
			src: `create variable named user set to {"name": "Ada", "age": 30}.
show user.
show user["name"].
user["age"] is now 31.
user["role"] is now "admin".
show call keys with user.
show call values with user.
show call has_key with user and "role".
show call get with user and "missing" and "none".
show call delete with user and "role".
show call has_key with user and "role".`,
			want: "{\"age\": 30, \"name\": \"Ada\"}\nAda\n[\"age\", \"name\", \"role\"]\n[31, \"Ada\", \"admin\"]\ntrue\nnone\ntrue\nfalse\n",
		},
		{
			name: "for each over list text and map",
			src: `create variable named total set to 0.
for each n in [1, 2, 3, 4].
total is now total plus n.
end each.
show total.
for each ch in "hi".
show ch.
end each.
create variable named m set to {"b": 2, "a": 1}.
for each k in m.
show k plus "=" plus m[k].
end each.`,
			want: "10\nh\ni\na=1\nb=2\n",
		},
		{
			name: "for each with give back inside function",
			src: `define find_first_big with items.
for each x in items.
check if x is greater than 10.
give back x.
end check.
end each.
give back -1.
end define.
show call find_first_big with [2, 5, 14, 20].
show call find_first_big with [1, 2, 3].`,
			want: "14\n-1\n",
		},
		{
			name: "text indexing slice and stdlib text",
			src: `use "text".
create variable named s set to "  Hello Engo  ".
create variable named t set to call text.trim with s.
show call text.upper with t.
show call text.lower with t.
show t[0].
show call slice with t and 0 and 5.
create variable named parts set to call text.split with t and " ".
show parts.
show call text.join with parts and "-".
show call text.replace with t and "Engo" and "World".
show call text.starts_with with t and "He".
show call text.ends_with with t and "go".
show call text.index_of with t and "Engo".
show call contains with t and "Engo".`,
			want: "HELLO ENGO\nhello engo\nH\nHello\n[\"Hello\", \"Engo\"]\nHello-Engo\nHello World\ntrue\ntrue\n6\ntrue\n",
		},
		{
			name: "math and conversion builtins",
			src: `use "math".
show call math.abs with -42.
show call math.floor with 3.7.
show call math.ceil with 3.1.
show call math.round with 2.5.
show call math.format with (0.1 plus 0.2) and 2.
show call math.sqrt with 25.
show call math.pow with 2 and 8.
show call math.min with 9 and 3.
show call math.max with 9 and 3.
show call type_of with [1].
show call type_of with {"a": 1}.
show (call to_number with "42") plus 8.
show (call to_text with 123) plus "!".`,
			want: "42\n3\n4\n3\n0.30\n5.0\n256.0\n3\n9\nlist\nmap\n50\n123!\n",
		},
		{
			name: "time format deterministic",
			src: `use "time".
show call time.format with 0 and "date".
show call time.format with 0 and "datetime".`,
			want: "1970-01-01\n1970-01-01 00:00:00\n",
		},
		{
			name:  "ask input",
			src:   "create variable named name set to ask \"Name: \".\ncreate variable named city set to ask \"City: \".\nshow name plus \" from \" plus city.",
			stdin: "Ada\nLahore\n",
			want:  "Name: City: Ada from Lahore\n",
		},
		{
			name: "range remove and contains",
			src: `create variable named r set to call range with 1 and 5.
show r.
show call remove with r and 1.
show r.
show call contains with r and 3.
show call contains with r and 2.`,
			want: "[1, 2, 3, 4]\n2\n[1, 3, 4]\ntrue\nfalse\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotVM, err := runVMWithIO(tc.src, ".", tc.stdin)
			if err != nil {
				t.Fatalf("VM error: %v", err)
			}
			if gotVM != tc.want {
				t.Errorf("VM output = %q, want %q", gotVM, tc.want)
			}
			gotEval, err := runEvalWithIO(tc.src, ".", tc.stdin)
			if err != nil {
				t.Fatalf("Eval error: %v", err)
			}
			if gotEval != tc.want {
				t.Errorf("Eval output = %q, want %q", gotEval, tc.want)
			}
		})
	}
}

func TestM4FileIOAndModulesAcrossEngines(t *testing.T) {
	dir := t.TempDir()
	dataPath := filepath.Join(dir, "out.txt")
	modPath := filepath.Join(dir, "math_helpers.eng")
	modSrc := `define square with x.
give back x times x.
end define.
define sum_squares with a and b.
give back (call square with a) plus (call square with b).
end define.`
	if err := os.WriteFile(modPath, []byte(modSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	mainSrc := fmt.Sprintf(`use "math_helpers.eng" as mh.
create variable named res set to call mh.sum_squares with 3 and 4.
call write_file with %q and ("result=" plus res).
call append_file with %q and "\nok".
show call file_exists with %q.
show call read_file with %q.`, dataPath, dataPath, dataPath, dataPath)

	want := "true\nresult=25\nok\n"

	gotVM, err := runVMWithIO(mainSrc, dir, "")
	if err != nil {
		t.Fatalf("VM error: %v", err)
	}
	if gotVM != want {
		t.Errorf("VM output = %q, want %q", gotVM, want)
	}
	gotEval, err := runEvalWithIO(mainSrc, dir, "")
	if err != nil {
		t.Fatalf("Eval error: %v", err)
	}
	if gotEval != want {
		t.Errorf("Eval output = %q, want %q", gotEval, want)
	}
}

func TestM4ErrorsInBothEngines(t *testing.T) {
	tests := []struct {
		name          string
		src           string
		vmErrContains string
	}{
		{"list index out of range", "create variable named a set to [1, 2].\nshow a[5].", "out of range"},
		{"map missing key", "create variable named m set to {\"a\": 1}.\nshow m[\"b\"].", "not found in map"},
		{"unhashable map key", "create variable named m set to {[1]: 2}.\nshow m.", "cannot use list as a map key"},
		{"for each on number", "for each x in 42.\nshow x.\nend each.", "cannot loop over number"},
		{"pop empty list", "create variable named a set to [].\nshow call pop with a.", "empty list"},
		{"redefine builtin", "define length with x.\ngive back 0.\nend define.", "built-in function"},
		{"builtin wrong arity", "show call length with 1 and 2.", "takes 1 value"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runVMWithIO(tc.src, ".", "")
			if err == nil {
				t.Fatalf("VM: expected error, got output %q", out)
			}
			if !strings.Contains(err.Error(), tc.vmErrContains) {
				t.Errorf("VM error %q missing %q", err, tc.vmErrContains)
			}
			if _, err := runEvalWithIO(tc.src, ".", ""); err == nil {
				t.Errorf("Eval: expected error, got none")
			}
		})
	}
}

func TestForEachLeavesStackBalanced(t *testing.T) {
	bc, err := pipeline.CompileSource("create variable named s set to 0.\nfor each x in [1, 2, 3].\ns is now s plus x.\nend each.\nshow s.")
	if err != nil {
		t.Fatal(err)
	}
	machine := vm.New(bc)
	var out bytes.Buffer
	machine.Out = &out
	if err := machine.Run(); err != nil || out.String() != "6\n" || machine.StackDepth() != 0 {
		t.Errorf("out %q depth %d err %v", out.String(), machine.StackDepth(), err)
	}
}
