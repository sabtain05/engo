package lexer

import (
	"testing"

	"github.com/sabtain05/engo/internal/token"
)

func lexAll(src string) []token.Token {
	l := New(src)
	var toks []token.Token
	for {
		t := l.NextToken()
		toks = append(toks, t)
		if t.Type == token.EOF {
			return toks
		}
	}
}

func types(toks []token.Token) []token.Type {
	out := make([]token.Type, len(toks))
	for i, t := range toks {
		out[i] = t.Type
	}
	return out
}

func equalTypes(a, b []token.Type) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTokensAndPositions(t *testing.T) {
	toks := lexAll("create variable named score.\nmake dynamic field ammo.")
	want := []token.Type{token.CREATE_VAR, token.IDENT, token.DELIMITER, token.DELIMITER,
		token.CREATE_VAR, token.IDENT, token.DELIMITER, token.EOF}
	if !equalTypes(types(toks), want) {
		t.Fatalf("got %v, want %v", types(toks), want)
	}
	if ammo := toks[5]; ammo.Line != 2 || ammo.Col != 20 {
		t.Errorf("'ammo' at %d:%d, want 2:20", ammo.Line, ammo.Col)
	}
}

func TestWholeWordPhrases(t *testing.T) {
	for _, word := range []string{"plusone", "SHOWCASE", "android", "notable", "isPrime", "modest", "truest"} {
		if tok := New(word).NextToken(); tok.Type != token.IDENT || tok.Literal != word {
			t.Errorf("%q lexed as %+v, want IDENT", word, tok)
		}
	}
}

func TestKeywordsAreCaseInsensitiveAndCanonical(t *testing.T) {
	tok := New("IS GREATER THAN").NextToken()
	if tok.Type != token.GREATER_THAN || tok.Literal != "is greater than" {
		t.Errorf("got %+v", tok)
	}
}

func TestLongestPhraseWins(t *testing.T) {
	cases := map[string]token.Type{
		"is greater than or equal to": token.GREATER_EQUAL,
		"is greater than":             token.GREATER_THAN,
		"is less than or equal to":    token.LESS_EQUAL,
		"is at least":                 token.GREATER_EQUAL,
		"is at most":                  token.LESS_EQUAL,
		"is not equal to":             token.NOT_EQUAL,
		"otherwise check if":          token.ELSE_IF,
		"otherwise":                   token.ELSE,
	}
	for src, want := range cases {
		toks := lexAll(src)
		if len(toks) != 2 || toks[0].Type != want {
			t.Errorf("%q lexed as %v, want [%s EOF]", src, types(toks), want)
		}
	}
}

func TestFlexibleSpacingInsidePhrases(t *testing.T) {
	toks := lexAll("check    if\tx   is   at   least 3")
	want := []token.Type{token.IF_CONDITION, token.IDENT, token.GREATER_EQUAL, token.NUMBER, token.EOF}
	if !equalTypes(types(toks), want) {
		t.Errorf("got %v, want %v", types(toks), want)
	}
	toks = lexAll("check\nif")
	if toks[0].Type == token.IF_CONDITION {
		t.Errorf("a phrase must not span lines")
	}
}

func TestDecimalsAndSentenceDots(t *testing.T) {
	toks := lexAll("show 3.14. show 5.\nshow 7.")
	want := []token.Type{token.SHOW, token.FLOAT, token.DELIMITER,
		token.SHOW, token.NUMBER, token.DELIMITER, token.DELIMITER,
		token.SHOW, token.NUMBER, token.DELIMITER, token.EOF}
	if !equalTypes(types(toks), want) {
		t.Fatalf("got %v, want %v", types(toks), want)
	}
	if toks[1].Literal != "3.14" {
		t.Errorf("float literal = %q", toks[1].Literal)
	}
}

func TestComments(t *testing.T) {
	toks := lexAll("# whole line\nshow 1. # trailing\nshow \"# not a comment\".")
	want := []token.Type{token.DELIMITER, token.SHOW, token.NUMBER, token.DELIMITER, token.DELIMITER,
		token.SHOW, token.STRING, token.DELIMITER, token.EOF}
	if !equalTypes(types(toks), want) {
		t.Fatalf("got %v, want %v", types(toks), want)
	}
	if toks[6].Literal != "# not a comment" {
		t.Errorf("string literal = %q", toks[6].Literal)
	}
}

func TestContextualFillerWords(t *testing.T) {
	toks := lexAll("create variable named x. create variable called y.")
	want := []token.Type{token.CREATE_VAR, token.IDENT, token.DELIMITER, token.CREATE_VAR, token.IDENT, token.DELIMITER, token.EOF}
	if !equalTypes(types(toks), want) {
		t.Errorf("got %v, want %v", types(toks), want)
	}
	if tok := New("please show 1.").NextToken(); tok.Type != token.SHOW {
		t.Errorf("'please' not skipped: %+v", tok)
	}
	for _, name := range []string{"a", "it", "value", "the", "with", "named", "by", "please"} {
		toks := lexAll("show " + name + " plus 1.")
		if toks[1].Type != token.IDENT || toks[1].Literal != name {
			t.Errorf("%q should be a name here, got %+v", name, toks[1])
		}
	}
	toks = lexAll("create variable it.")
	if toks[1].Type != token.IDENT || toks[1].Literal != "it" {
		t.Errorf("got %+v", toks[1])
	}
}

func TestUnterminatedString(t *testing.T) {
	if tok := New(`"oops`).NextToken(); tok.Type != token.ILLEGAL {
		t.Errorf("got %+v, want ILLEGAL", tok)
	}
}

func TestStringEscapesAndMultilinePositions(t *testing.T) {
	toks := lexAll("show \"a\\nb\\\"c\".\nshow \"x\ny\". show z.")
	if toks[1].Literal != "a\nb\"c" {
		t.Errorf("escapes: %q", toks[1].Literal)
	}
	last := toks[len(toks)-4]
	if last.Type != token.SHOW || last.Line != 3 {
		t.Errorf("position after multiline string: %+v", last)
	}
}

func TestNoPanicOnArbitraryInput(t *testing.T) {
	inputs := []string{"", "\x00\xff\xfe", "((((", "....", "\"", "#", "\u00e9\u00e8", "is", "is not", "otherwise  ", "3.", ".5"}
	for _, in := range inputs {
		lexAll(in)
	}
}

func TestFunctionKeywords(t *testing.T) {
	cases := map[string]token.Type{
		"define":      token.DEFINE,
		"end define":  token.END_DEFINE,
		"give back":   token.GIVE_BACK,
		"call":        token.CALL,
		"GIVE   BACK": token.GIVE_BACK,
	}
	for src, want := range cases {
		toks := lexAll(src)
		if len(toks) != 2 || toks[0].Type != want {
			t.Errorf("%q lexed as %v, want [%s EOF]", src, types(toks), want)
		}
	}
	for _, word := range []string{"called", "callback", "defined", "definitely", "gives", "calls"} {
		if tok := New(word).NextToken(); tok.Type != token.IDENT {
			t.Errorf("%q lexed as %+v, want IDENT", word, tok)
		}
	}
	if tok := New("with").NextToken(); tok.Type != token.IDENT {
		t.Errorf("'with' should be a plain name, got %+v", tok)
	}
}
