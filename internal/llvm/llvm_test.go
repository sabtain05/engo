package llvm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/parser"
)

func generate(t *testing.T, src string) (string, error) {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors) > 0 {
		t.Fatalf("syntax errors: %v", p.Errors)
	}
	path := filepath.Join(t.TempDir(), "out.ll")
	if err := NewGenerator().GenerateIR(prog, path); err != nil {
		return "", err
	}
	ir, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(ir), nil
}

func TestSupportedSubset(t *testing.T) {
	ir, err := generate(t, "create variable named a set to 2.\ncreate variable named b set to a plus 3 times 4.\ncreate variable named c.\ncreate variable named d set to b minus a divided by 1.")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"define dso_local i32 @main()", "alloca i32", "store i32", "add nsw i32", "mul nsw i32", "sub nsw i32", "sdiv i32", "load i32", "ret i32 0"} {
		if !strings.Contains(ir, want) {
			t.Errorf("IR missing %q:\n%s", want, ir)
		}
	}
}

func TestUnsupportedConstructsAreErrorsNotSilentlyDropped(t *testing.T) {
	cases := map[string]string{
		"show 1.": "does not support",
		"create variable named s set to \"text\".":         "does not support",
		"create variable named x set to 1.5.":              "does not support",
		"create variable named x set to true.":             "does not support",
		"create variable named x set to 1 is less than 2.": "does not support",
		"check if true.\nend check.":                       "does not support",
		"define f.\nend define.":                           "does not support",
		"create variable named x set to -1.":               "does not support",
	}
	for src, want := range cases {
		if _, err := generate(t, src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error containing %q", src, err, want)
		}
	}
}

func TestWriteFailureIsReported(t *testing.T) {
	p := parser.New(lexer.New("create variable named x."))
	prog := p.ParseProgram()
	bad := filepath.Join(t.TempDir(), "no-such-dir", "out.ll")
	if err := NewGenerator().GenerateIR(prog, bad); err == nil {
		t.Error("expected a write error")
	}
}
