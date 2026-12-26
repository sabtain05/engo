package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/version"
)

func TestCLIVersion(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"version"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (%s)", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "engo "+version.Version {
		t.Fatalf("expected %q, got %q", "engo "+version.Version, out.String())
	}
}

func TestCLIRunWithNoIOAndAllowDir(t *testing.T) {
	dir := t.TempDir()
	allowed := filepath.Join(dir, "safe")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "io.eng")
	inside := filepath.Join(allowed, "a.txt")
	src := "call write_file with \"" + filepath.ToSlash(inside) + "\" and \"hi\".\nshow call read_file with \"" + filepath.ToSlash(inside) + "\".\n"
	if err := os.WriteFile(script, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"run", "--no-io", script}, strings.NewReader(""), &out, &errBuf)
	if code == 0 || !strings.Contains(errBuf.String(), "security policy violation") {
		t.Fatalf("expected --no-io failure, got code=%d stderr=%q", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"run", "--allow-dir", allowed, "--max-file-size", "1024", script}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected --allow-dir success, got code=%d stderr=%q", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "hi" {
		t.Fatalf("expected 'hi', got %q", out.String())
	}
}

func TestCLIMaxTextAndSysArgsExit(t *testing.T) {
	dir := t.TempDir()
	textScript := filepath.Join(dir, "grow.eng")
	if err := os.WriteFile(textScript, []byte("create variable named s set to \"abcdef\".\ns is now s plus s.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if code := run([]string{"run", "--max-text", "8", textScript}, strings.NewReader(""), &out, &errBuf); code == 0 {
		t.Fatal("expected --max-text to stop string growth")
	}

	cliScript := filepath.Join(dir, "cli.eng")
	src := "use \"sys\".\nshow call sys.args.\ncall sys.exit with 4.\n"
	if err := os.WriteFile(cliScript, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code := run([]string{"run", cliScript, "alpha", "beta"}, strings.NewReader(""), &out, &errBuf)
	if code != 4 {
		t.Fatalf("expected exit code 4, got %d (stderr=%q)", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != `["alpha", "beta"]` {
		t.Fatalf(`expected '["alpha", "beta"]', got %q`, out.String())
	}
}

func TestCLIBuildCmd(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "hello.eng")
	outBin := filepath.Join(dir, "hello_bin")
	if err := os.WriteFile(script, []byte("show \"hi\".\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if code := run([]string{"build", script, "-o", outBin}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("build failed: code=%d stderr=%q", code, errBuf.String())
	}
	if _, err := os.Stat(outBin); err != nil {
		t.Fatalf("expected built binary at %s: %v", outBin, err)
	}
}

func TestCLICheckFmtAndTest(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.eng")
	if err := os.WriteFile(file, []byte("check if true.\nshow 1.\nend check.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := run([]string{"check", file}, strings.NewReader(""), &out, &errBuf); code != 0 || strings.TrimSpace(out.String()) != "OK" {
		t.Fatalf("check failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"fmt", "-c", file}, strings.NewReader(""), &out, &errBuf); code == 0 {
		t.Fatal("expected fmt -c to flag unformatted file")
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"fmt", "-w", file}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("fmt -w failed: code=%d err=%q", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"fmt", "-c", file}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("expected fmt -c to pass after -w, got code=%d", code)
	}

	testFile := filepath.Join(dir, "math_test.eng")
	if err := os.WriteFile(testFile, []byte("define test_add.\n    show 1 plus 1.\nend define.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"test", dir}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("test command failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}

func TestCLIFmtPreservesMultilineStringSemanticsAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "multiline.eng")
	src := "show \"first line\r\n    leading spaces\n\t\tleading tabs\r\n\n    trailing spaces  \r\nend\".\r\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var before, after, errBuf bytes.Buffer
	if code := run([]string{"run", file}, strings.NewReader(""), &before, &errBuf); code != 0 {
		t.Fatalf("initial run failed: code=%d err=%q", code, errBuf.String())
	}
	if code := run([]string{"fmt", "-w", file}, strings.NewReader(""), &after, &errBuf); code != 0 {
		t.Fatalf("first format failed: code=%d err=%q", code, errBuf.String())
	}
	formatted, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"fmt", "-w", file}, strings.NewReader(""), &after, &errBuf); code != 0 {
		t.Fatalf("second format failed: code=%d err=%q", code, errBuf.String())
	}
	formattedAgain, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(formattedAgain, formatted) {
		t.Fatalf("formatter is not idempotent:\nfirst:  %q\nsecond: %q", formatted, formattedAgain)
	}
	if code := run([]string{"run", file}, strings.NewReader(""), &after, &errBuf); code != 0 {
		t.Fatalf("formatted run failed: code=%d err=%q", code, errBuf.String())
	}
	if !bytes.Equal(after.Bytes(), before.Bytes()) {
		t.Fatalf("formatting changed program output:\nbefore: %q\nafter:  %q", before.String(), after.String())
	}
}

func TestCLIFmtCheckAcceptsCRLFOutsideStrings(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"single-line": "show \"ok\".\r\n",
		"multiline":   "show \"first\r\n    second\n\tthird\".\r\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(dir, name+".eng")
			if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			var out, errBuf bytes.Buffer
			if code := run([]string{"fmt", "-c", file}, strings.NewReader(""), &out, &errBuf); code != 0 {
				t.Fatalf("fmt -c rejected CRLF outside strings: code=%d out=%q err=%q", code, out.String(), errBuf.String())
			}
		})
	}
}

func TestCLITestRunPattern(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "math_test.eng")
	src := `define test_add.
    show 1 plus 1.
end define.

define test_subtract.
    show 2 minus 1.
end define.
`
	if err := os.WriteFile(testFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"test", dir, "-run", "^test_add$"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatalf("filtered test command failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "test_add") || strings.Contains(out.String(), "test_subtract") {
		t.Fatalf("unexpected filtered output: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"test", "-run", "[", dir}, strings.NewReader(""), &out, &errBuf)
	if code == 0 || !strings.Contains(errBuf.String(), "invalid test pattern") {
		t.Fatalf("expected invalid pattern error, got code=%d stderr=%q", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"test", "--run=^test_add$", dir}, strings.NewReader(""), &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), "test_add") || strings.Contains(out.String(), "test_subtract") {
		t.Fatalf("expected --run= to filter tests, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"test", "--unknown-flag", dir}, strings.NewReader(""), &out, &errBuf)
	if code != 2 || !strings.Contains(errBuf.String(), "unknown flag: --unknown-flag") {
		t.Fatalf("expected exit 2 unknown flag error, got code=%d stderr=%q", code, errBuf.String())
	}
}

func TestCLIMaxOutputHelpVersionAndMultiFileCheck(t *testing.T) {
	dir := t.TempDir()
	loud := filepath.Join(dir, "loud.eng")
	if err := os.WriteFile(loud, []byte("show \"0123456789\".\nshow \"abcdefghij\".\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"run", "--max-output", "12", loud}, strings.NewReader(""), &out, &errBuf)
	if code != 1 || !strings.Contains(errBuf.String(), "output exceeds maximum length") {
		t.Fatalf("expected --max-output failure, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"run", "--max-output=0", loud}, strings.NewReader(""), &out, &errBuf)
	if code != 2 || !strings.Contains(errBuf.String(), "invalid --max-output value") {
		t.Fatalf("expected invalid --max-output error, got code=%d err=%q", code, errBuf.String())
	}

	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		out.Reset()
		errBuf.Reset()
		if code := run(args, strings.NewReader(""), &out, &errBuf); code != 0 || !strings.Contains(out.String(), "--max-output") {
			t.Fatalf("help args %v failed: code=%d out=%q err=%q", args, code, out.String(), errBuf.String())
		}
	}

	for _, args := range [][]string{{"--version"}, {"-v"}} {
		out.Reset()
		errBuf.Reset()
		if code := run(args, strings.NewReader(""), &out, &errBuf); code != 0 || strings.TrimSpace(out.String()) != "engo "+version.Version {
			t.Fatalf("version args %v failed: code=%d out=%q err=%q", args, code, out.String(), errBuf.String())
		}
	}

	good := filepath.Join(dir, "good.eng")
	bad := filepath.Join(dir, "bad.eng")
	if err := os.WriteFile(good, []byte("show 1.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("show .\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", good, bad}, strings.NewReader(""), &out, &errBuf); code != 1 {
		t.Fatalf("expected multi-file check with bad file to fail with code 1, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
