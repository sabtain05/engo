package engo_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/sabtain05/engo/pkg/engo"
)

type recordingWriter struct {
	writes []string
}

func (w *recordingWriter) Write(p []byte) (int, error) {
	w.writes = append(w.writes, string(p))
	return len(p), nil
}

func TestRunSandboxedBasic(t *testing.T) {
	res, err := engo.RunSandboxed(`
		create variable named x set to 6.
		create variable named y set to 7.
		show x times y.
	`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.TrimSpace(res.Output) != "42" {
		t.Fatalf("expected 42, got %q", res.Output)
	}
	if res.ExitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", res.ExitCode)
	}
}

func TestSandboxOutputLimitExactAndOverLimit(t *testing.T) {
	opts := engo.DefaultSandboxOptions()
	opts.MaxOutputBytes = 3
	res, err := engo.Run(`show "ok".`, opts)
	if err != nil {
		t.Fatalf("expected output at the exact limit to succeed, got %v", err)
	}
	if res.Output != "ok\n" {
		t.Fatalf("expected output %q, got %q", "ok\n", res.Output)
	}

	res, err = engo.Run(`
		try.
			show "a".
			show "bc".
		on error as err.
			show "caught".
		end try.
	`, opts)
	if err == nil || !strings.Contains(err.Error(), "output exceeds maximum length") {
		t.Fatalf("expected output limit error, got %v", err)
	}
	if res.Output != "a\n" {
		t.Fatalf("expected only within-limit output, got %q", res.Output)
	}
}

func TestDefaultSandboxOutputLimit(t *testing.T) {
	opts := engo.DefaultSandboxOptions()
	if opts.MaxOutputBytes != 1<<20 {
		t.Fatalf("expected default output limit of %d bytes, got %d", 1<<20, opts.MaxOutputBytes)
	}

	line := strings.Repeat("a", 1024)
	source := `create variable named i set to 0.
repeat while i is less than 1025.
	show "` + line + `".
	i is now i plus 1.
end repeat.`
	res, err := engo.Run(source, opts)
	if err == nil || !strings.Contains(err.Error(), "output exceeds maximum length") {
		t.Fatalf("expected default output limit error, got %v", err)
	}
	if len(res.Output) > opts.MaxOutputBytes {
		t.Fatalf("captured output exceeded default limit: %d > %d", len(res.Output), opts.MaxOutputBytes)
	}
}

func TestSandboxOutputStreamsToCustomWriter(t *testing.T) {
	opts := engo.DefaultSandboxOptions()
	opts.MaxOutputBytes = 4
	writer := &recordingWriter{}
	opts.Stdout = writer

	res, err := engo.Run(`show "a". show "b".`, opts)
	if err != nil {
		t.Fatalf("expected streamed output to succeed, got %v", err)
	}
	if res.Output != "a\nb\n" || !bytes.Equal([]byte(strings.Join(writer.writes, "")), []byte(res.Output)) {
		t.Fatalf("expected captured and streamed output %q, got result=%q writes=%q", "a\nb\n", res.Output, writer.writes)
	}
	if len(writer.writes) != 2 {
		t.Fatalf("expected output to stream as two writes, got %d", len(writer.writes))
	}
}

func TestCompileOnceRunMany(t *testing.T) {
	opts := engo.DefaultSandboxOptions()
	prog, err := engo.Compile(`
		use "sys".
		create variable named line set to call sys.read_line.
		show line plus ":" plus call to_text with call length with call sys.args.
	`, opts)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}

	opts1 := opts
	opts1.Stdin = strings.NewReader("first\n")
	opts1.Args = []string{"a"}
	r1, err := prog.Run(opts1)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	if strings.TrimSpace(r1.Output) != "first:1" {
		t.Fatalf("expected first:1, got %q", r1.Output)
	}

	opts2 := opts
	opts2.Stdin = strings.NewReader("second\n")
	opts2.Args = []string{"a", "b", "c"}
	r2, err := prog.Run(opts2)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if strings.TrimSpace(r2.Output) != "second:3" {
		t.Fatalf("expected second:3, got %q", r2.Output)
	}
}

func TestSandboxBlocksIOAndLimits(t *testing.T) {
	if _, err := engo.RunSandboxed(`show call read_file with "go.mod".`); err == nil {
		t.Fatal("expected read_file to be blocked under DefaultSandboxOptions")
	}

	opts := engo.DefaultSandboxOptions()
	opts.MaxSteps = 500
	opts.Timeout = 500 * time.Millisecond
	if _, err := engo.Run(`repeat while true. end repeat.`, opts); err == nil {
		t.Fatal("expected infinite loop to hit MaxSteps limit")
	}

	optsText := engo.DefaultSandboxOptions()
	optsText.MaxTextLen = 64
	_, err := engo.Run(`
		create variable named s set to "aaaaaaaa".
		create variable named i set to 0.
		repeat while i is less than 10.
			s is now s plus s.
			i is now i plus 1.
		end repeat.
	`, optsText)
	if err == nil {
		t.Fatal("expected text doubling to hit MaxTextLen limit")
	}
}

func TestExitCodeHandling(t *testing.T) {
	res, err := engo.RunSandboxed(`
		use "sys".
		show "stopping".
		call sys.exit with 42.
	`)
	if err == nil {
		t.Fatal("expected non-zero exit error")
	}
	code, ok := engo.ExitCode(err)
	if !ok || code != 42 || res.ExitCode != 42 {
		t.Fatalf("expected exit code 42, got code=%d ok=%v res=%d", code, ok, res.ExitCode)
	}
	if strings.TrimSpace(res.Output) != "stopping" {
		t.Fatalf("expected output 'stopping', got %q", res.Output)
	}
}

func TestCheckSyntax(t *testing.T) {
	if err := engo.Check(`show "ok".`, engo.DefaultSandboxOptions()); err != nil {
		t.Fatalf("expected valid syntax, got %v", err)
	}
	if err := engo.Check(`check if true. show "unclosed".`, engo.DefaultSandboxOptions()); err == nil {
		t.Fatal("expected syntax error")
	}
}
