package lexer

import (
	"testing"

	"github.com/sabtain05/engo/internal/token"
)

func FuzzLexer(f *testing.F) {
	seeds := []string{
		"",
		"create variable named x set to 42.",
		"try.\nshow 1 divided by 0.\non error as e.\nshow e.\nend try.",
		`show [1, 2, {"a": "b"}].`,
		"for each item in [1, 2, 3].\nshow item.\nend each.",
		"use \"math\".\nshow call math.sqrt with 16.",
		"\"unterminated",
		"# comment\n3.14159",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		l := New(src)
		for i := 0; i < len(src)+16; i++ {
			tok := l.NextToken()
			if tok.Type == token.EOF {
				return
			}
		}
		t.Fatalf("lexer did not terminate on input of length %d", len(src))
	})
}
