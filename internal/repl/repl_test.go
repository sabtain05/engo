package repl

import (
	"bytes"
	"strings"
	"testing"
)

func runREPL(input string) string {
	var out bytes.Buffer
	Start(strings.NewReader(input), &out)
	return out.String()
}

func TestREPLStatePersistenceAndMultiLineBlocks(t *testing.T) {
	input := strings.Join([]string{
		`create variable named x set to 10.`,
		`define add_x with n.`,
		`    give back n plus x.`,
		`end define.`,
		`show call add_x with 5.`,
		`exit`,
		``,
	}, "\n")

	out := runREPL(input)
	if !strings.Contains(out, "15\n") {
		t.Fatalf("expected 15 in output, got:\n%s", out)
	}
	if !strings.Contains(out, continuePrompt) {
		t.Fatalf("expected continuation prompt for multi-line block, got:\n%s", out)
	}
	if !strings.Contains(out, "Goodbye!") {
		t.Fatalf("expected Goodbye! on exit, got:\n%s", out)
	}
}

func TestREPLAskAndReadLineShareInputStream(t *testing.T) {
	input := strings.Join([]string{
		`create variable named name set to ask "Name: ".`,
		`Ada`,
		`show "Hello " plus name.`,
		`create variable named line set to call sys.read_line.`,
		`Lovelace`,
		`show line.`,
		`quit`,
		``,
	}, "\n")

	out := runREPL(input)
	if !strings.Contains(out, "Name: ") {
		t.Fatalf("expected ask prompt in output, got:\n%s", out)
	}
	if !strings.Contains(out, "Hello Ada\n") {
		t.Fatalf("expected ask response to be read from REPL input stream, got:\n%s", out)
	}
	if !strings.Contains(out, "Lovelace\n") {
		t.Fatalf("expected sys.read_line response to be read from REPL input stream, got:\n%s", out)
	}
	if !strings.Contains(out, "Goodbye!") {
		t.Fatalf("expected quit alias to exit cleanly, got:\n%s", out)
	}
}

func TestREPLCancelResetHelpAndErrorRecovery(t *testing.T) {
	input := strings.Join([]string{
		`help`,
		`create variable named secret set to 99.`,
		`define unfinished.`,
		`cancel`,
		`show .`,
		`show secret.`,
		`reset`,
		`show secret.`,
		`exit`,
		``,
	}, "\n")

	out := runREPL(input)
	if !strings.Contains(out, "REPL commands:") {
		t.Fatalf("expected help output, got:\n%s", out)
	}
	if !strings.Contains(out, "Syntax Error:") {
		t.Fatalf("expected syntax error recovery, got:\n%s", out)
	}
	if !strings.Contains(out, "99\n") {
		t.Fatalf("expected session state to survive cancel and syntax error, got:\n%s", out)
	}
	if !strings.Contains(out, "Session state cleared.") {
		t.Fatalf("expected reset confirmation, got:\n%s", out)
	}
	if !strings.Contains(out, "Compile Error:") {
		t.Fatalf("expected undefined variable compile error after reset, got:\n%s", out)
	}
}

func TestREPLFinalLineWithoutTrailingNewline(t *testing.T) {
	out := runREPL(`show 6 times 7.`)
	if !strings.Contains(out, "42\n") {
		t.Fatalf("expected final line without trailing newline to execute, got:\n%s", out)
	}
}
