package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunnerPassAndFail(t *testing.T) {
	dir := t.TempDir()
	src := `define test_pass.
    create variable named x set to 2 plus 2.
    check if x is not equal to 4.
        raise "math broken".
    end check.
end define.

define test_fail.
    raise "expected failure".
end define.
`
	file := filepath.Join(dir, "sample_test.eng")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	sum, err := Run(dir, &out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum.Passed != 1 || sum.Failed != 1 {
		t.Fatalf("expected 1 passed and 1 failed, got %d passed, %d failed\n%s", sum.Passed, sum.Failed, out.String())
	}
	if !strings.Contains(out.String(), "PASS") || !strings.Contains(out.String(), "FAIL") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func TestRunnerPatternMatchesNestedTests(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		filepath.Join(dir, "root_test.eng"): `define test_add.
    show 1 plus 1.
end define.

define test_subtract.
    show 2 minus 1.
end define.
`,
		filepath.Join(dir, "nested", "nested_test.eng"): `define test_nested.
    show 3.
end define.
`,
	}
	for path, src := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var out bytes.Buffer
	sum, err := RunWithPattern(dir, `^test_(add|nested)$`, &out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum.Passed != 2 || sum.Failed != 0 {
		t.Fatalf("expected 2 passed and 0 failed, got %d passed, %d failed\n%s", sum.Passed, sum.Failed, out.String())
	}
	if !strings.Contains(out.String(), "root_test.eng::test_add") || !strings.Contains(out.String(), "nested_test.eng::test_nested") || strings.Contains(out.String(), "test_subtract") {
		t.Fatalf("unexpected filtered output: %s", out.String())
	}

	out.Reset()
	sum, err = RunWithPattern(dir, `^test_missing$`, &out)
	if err != nil {
		t.Fatalf("unexpected error for non-matching pattern: %v", err)
	}
	if sum.Passed != 0 || sum.Failed != 0 || !strings.Contains(out.String(), "0 passed, 0 failed") {
		t.Fatalf("expected no matching tests, got %d passed and %d failed\n%s", sum.Passed, sum.Failed, out.String())
	}
}

func TestRunnerRejectsInvalidPattern(t *testing.T) {
	var out bytes.Buffer
	if _, err := RunWithPattern(t.TempDir(), "[", &out); err == nil {
		t.Fatal("expected invalid pattern to fail")
	}
}
