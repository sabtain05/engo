package parser

import (
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/lexer"
)

func parse(src string) (*Parser, *ast.Program) {
	p := New(lexer.New(src))
	prog := p.ParseProgram()
	return p, prog
}

func TestPrecedenceAndShape(t *testing.T) {
	tests := []struct{ src, want string }{
		{"show 1 plus 2 times 3.", "show (1 + (2 * 3))."},
		{"show 1 minus 2 minus 3.", "show ((1 - 2) - 3)."},
		{"show (1 plus 2) times 3.", "show ((1 + 2) * 3)."},
		{"show -5 plus 3.", "show ((-5) + 3)."},
		{"show 10 minus -5.", "show (10 - (-5))."},
		{"show - - 2.", "show (-(-2))."},
		{"show 7 mod 3 times 2.", "show ((7 % 3) * 2)."},
		{"show a equals 1 or b equals 2 and c.", "show ((a == 1) or ((b == 2) and c))."},
		{"show not a equals 1.", "show (not (a == 1))."},
		{"show not a and b.", "show ((not a) and b)."},
		{"show not (a or b).", "show (not (a or b))."},
		{"show a is at least 1 and a is less than 9.", "show ((a >= 1) and (a < 9))."},
		{"show a is not equal to b.", "show (a != b)."},
		{"show true and nothing.", "show (true and nothing)."},
		{"show 1 is less than 2 equals true.", "show ((1 < 2) == true)."},
		{`show "a" plus "b".`, `show ("a" + "b").`},
		{"show 3.14 times 2.", "show (3.14 * 2)."},
		{"x is now x plus 1.", "x is now (x + 1)."},
		{"create variable named a.", "create variable a."},
		{"make dynamic field ammo set to 5.", "make dynamic field ammo set to 5."},
	}
	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			p, prog := parse(tc.src)
			if len(p.Errors) > 0 {
				t.Fatalf("errors: %v", p.Errors)
			}
			if got := prog.String(); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestOtherwiseChainShape(t *testing.T) {
	src := `check if a.
    show 1.
otherwise check if b.
    show 2.
otherwise.
    show 3.
end check.`
	p, prog := parse(src)
	if len(p.Errors) > 0 {
		t.Fatalf("errors: %v", p.Errors)
	}
	want := "check if (a) then { show 1. } otherwise { otherwise check if (b) then { show 2. } otherwise { show 3. } }"
	if got := prog.String(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestNestedBlocksAndSharedCloser(t *testing.T) {
	src := `repeat while a.
    check if b.
        show 1.
    otherwise.
        show 2.
    end check.
end repeat.
show 3.`
	p, prog := parse(src)
	if len(p.Errors) > 0 {
		t.Fatalf("errors: %v", p.Errors)
	}
	if len(prog.Statements) != 2 {
		t.Errorf("expected 2 top-level statements, got %d", len(prog.Statements))
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name, src, contains string
		incomplete          bool
	}{
		{"unterminated loop", "repeat until 1 equals 2.\nshow 1.", "never closed", true},
		{"unterminated if at EOF without period", "check if 1 equals 1", "never closed", true},
		{"unterminated otherwise", "check if 1 equals 1.\nshow 1.\notherwise.\nshow 2.", "never closed", true},
		{"wrong closer", "check if 1 equals 1.\nshow 1.\nend repeat.", "expected 'end check'", false},
		{"stray closer", "end check.", "no matching block", false},
		{"stray otherwise", "otherwise.", "no matching 'check if'", false},
		{"two otherwise branches", "check if a.\notherwise.\nshow 1.\notherwise.\nshow 2.\nend check.", "no matching 'check if'", false},
		{"otherwise inside loop but outside check", "repeat while a.\notherwise.\nend repeat.", "no matching 'check if'", false},
		{"missing period", "show 1 show 2.", "unexpected 'show'", false},
		{"bad value reports position", "create variable named x.\nshow .", "line 2:", false},
		{"missing variable name", "create variable .", "expected a variable name", false},
		{"reserved word as name", "create variable named plus.", "reserved word", false},
		{"reserved word true as name", "create variable named true.", "reserved word", false},
		{"bare identifier", "x.", "is now", false},
		{"unterminated string", `show "abc`, "unterminated string", false},
		{"unclosed paren", "show (1 plus 2.", "never closed", false},
		{"empty parens", "show ().", "expected a value", false},
		{"stray close paren", "show 1).", "unexpected ')'", false},
		{"huge integer", "show 99999999999999999999.", "too large", false},
		{"dangling operator", "show 1 plus.", "expected a value", false},
		{"illegal character", "show 1 @ 2.", "unexpected '@'", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := parse(tc.src)
			if len(p.Errors) == 0 {
				t.Fatalf("expected a syntax error")
			}
			joined := strings.Join(p.Errors, "\n")
			if !strings.Contains(joined, tc.contains) {
				t.Errorf("errors %q do not contain %q", joined, tc.contains)
			}
			if p.Incomplete != tc.incomplete {
				t.Errorf("Incomplete = %v, want %v", p.Incomplete, tc.incomplete)
			}
		})
	}
}

func TestFailedParsesNeverLeakNilNodes(t *testing.T) {
	for _, src := range []string{
		"create variable .", "show 1 plus.", "x is now .", "show .", "check if .",
		"show (.", "show not.", "show -.", "repeat while .", "otherwise check if .",
	} {
		p, prog := parse(src)
		if len(p.Errors) == 0 {
			t.Errorf("%q: expected errors", src)
		}
		for _, s := range prog.Statements {
			if s == nil {
				t.Errorf("%q: nil statement in program", src)
				continue
			}
			_ = s.String()
		}
	}
}

func TestParserTerminatesOnGarbage(t *testing.T) {
	for _, src := range []string{
		"", "....", "((((((", "))))", "show", "check if", "repeat while", "otherwise check if otherwise check if",
		"end end end", "\x00\xff", "show \"", "create variable", "x is now", "not not not",
	} {
		parse(src)
	}
}

func TestNumberLiteralsThatDoNotFit(t *testing.T) {
	huge := strings.Repeat("9", 400) + ".5"
	p, _ := parse("show " + huge + ".")
	if len(p.Errors) == 0 || !strings.Contains(p.Errors[0], "too large") {
		t.Errorf("huge decimal: %v", p.Errors)
	}
}

func TestErrorMessagesDescribeWhatWasFound(t *testing.T) {
	tests := []struct{ src, contains string }{
		{"show 1\x00.", "unexpected"},
		{"create variable named 5.", "expected a variable name after 'create variable' but found '5'"},
		{"x is now 1 2.", "unexpected '2'"},
		{"show (1 plus 2", "never closed"},
		{"define f with a, b.", "unexpected"},
	}
	for _, tc := range tests {
		p, _ := parse(tc.src)
		if len(p.Errors) == 0 || !strings.Contains(strings.Join(p.Errors, "\n"), tc.contains) {
			t.Errorf("%q: errors %v, want one containing %q", tc.src, p.Errors, tc.contains)
		}
	}
}
