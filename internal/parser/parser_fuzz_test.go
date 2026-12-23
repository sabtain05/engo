package parser

import (
	"testing"

	"github.com/sabtain05/engo/internal/lexer"
)

func FuzzParser(f *testing.F) {
	seeds := []string{
		"",
		"show 1 plus 2.",
		"define f with a and b.\ngive back a plus b.\nend define.",
		"try.\nraise \"boom\".\non error as e.\nshow e.\nend try.",
		"for each x in [1, 2].\nshow x.\nend each.",
		"create variable named m set to {\"a\": [1, 2]}.",
		"check if true.\nshow 1.\notherwise.\nshow 2.\nend check.",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		p := New(lexer.New(src))
		prog := p.ParseProgram()
		if prog == nil {
			t.Fatal("ParseProgram returned nil")
		}
		for _, s := range prog.Statements {
			if s == nil {
				t.Fatal("nil statement leaked into Program")
			}
			_ = s.String()
		}
	})
}
