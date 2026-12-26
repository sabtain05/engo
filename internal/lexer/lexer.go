package lexer

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/sabtain05/engo/internal/token"
)

type phrase struct {
	text  string
	words []string
	typ   token.Type
}

var phrases = func() []phrase {
	ps := make([]phrase, 0, len(token.Phrases))
	for text, typ := range token.Phrases {
		ps = append(ps, phrase{text: text, words: strings.Fields(text), typ: typ})
	}
	sort.Slice(ps, func(i, j int) bool {
		if len(ps[i].words) != len(ps[j].words) {
			return len(ps[i].words) > len(ps[j].words)
		}
		if len(ps[i].text) != len(ps[j].text) {
			return len(ps[i].text) > len(ps[j].text)
		}
		return ps[i].text < ps[j].text
	})
	return ps
}()

type Lexer struct {
	input     string
	source    string
	pos       int
	line      int
	lineStart int
	last      token.Type
}

func New(input string) *Lexer {
	return NewWithSource(input, "")
}

func NewWithSource(input, source string) *Lexer {
	return &Lexer{input: input, source: source, line: 1, last: token.DELIMITER}
}

func isLetter(ch byte) bool { return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') }
func isDigit(ch byte) bool  { return ch >= '0' && ch <= '9' }
func isWord(ch byte) bool   { return isLetter(ch) || isDigit(ch) || ch == '_' }

func (l *Lexer) tok(t token.Type, literal string, start int) token.Token {
	return token.Token{
		Type:    t,
		Literal: literal,
		Line:    l.line,
		Col:     start - l.lineStart + 1,
		Span:    token.Span{Start: start, End: l.pos},
		Source:  l.source,
	}
}

func (l *Lexer) NextToken() token.Token {
	tok := l.scan()
	l.last = tok.Type
	return tok
}

func (l *Lexer) scan() token.Token {
	for {
		l.skipWhitespace()
		if l.pos >= len(l.input) {
			return l.tok(token.EOF, "", l.pos)
		}

		start := l.pos
		ch := l.input[l.pos]

		switch ch {
		case '#':
			for l.pos < len(l.input) && l.input[l.pos] != '\n' {
				l.pos++
			}
			continue
		case '\n':
			t := l.tok(token.DELIMITER, "\n", start)
			t.Span.End = start + 1
			l.pos++
			l.line++
			l.lineStart = l.pos
			return t
		case '.':
			if l.last == token.IDENT && l.pos+1 < len(l.input) && (isLetter(l.input[l.pos+1]) || l.input[l.pos+1] == '_') {
				l.pos++
				return l.tok(token.DOT, ".", start)
			}
			l.pos++
			return l.tok(token.DELIMITER, ".", start)
		case '"':
			return l.readString()
		case '+':
			l.pos++
			return l.tok(token.PLUS, "+", start)
		case '-':
			l.pos++
			return l.tok(token.MINUS, "-", start)
		case '*':
			l.pos++
			return l.tok(token.MULTIPLY, "*", start)
		case '/':
			l.pos++
			return l.tok(token.DIVIDE, "/", start)
		case '(':
			l.pos++
			return l.tok(token.LPAREN, "(", start)
		case ')':
			l.pos++
			return l.tok(token.RPAREN, ")", start)
		case '[':
			l.pos++
			return l.tok(token.LBRACKET, "[", start)
		case ']':
			l.pos++
			return l.tok(token.RBRACKET, "]", start)
		case '{':
			l.pos++
			return l.tok(token.LBRACE, "{", start)
		case '}':
			l.pos++
			return l.tok(token.RBRACE, "}", start)
		case ',':
			l.pos++
			return l.tok(token.COMMA, ",", start)
		case ':':
			l.pos++
			return l.tok(token.COLON, ":", start)
		}

		if isDigit(ch) {
			return l.readNumber()
		}

		if l.last != token.DOT {
			if p, end, ok := l.matchPhrase(); ok {
				l.pos = end
				return l.tok(p.typ, p.text, start)
			}
		}

		if isLetter(ch) || ch == '_' {
			for l.pos < len(l.input) && isWord(l.input[l.pos]) {
				l.pos++
			}
			word := l.input[start:l.pos]
			lower := strings.ToLower(word)
			if l.last == token.CREATE_VAR && (lower == "named" || lower == "called") {
				continue
			}
			if l.last == token.DELIMITER && lower == "please" {
				continue
			}
			return l.tok(token.IDENT, word, start)
		}

		_, size := utf8.DecodeRuneInString(l.input[l.pos:])
		l.pos += size
		return l.tok(token.ILLEGAL, l.input[start:l.pos], start)
	}
}

func (l *Lexer) readNumber() token.Token {
	start := l.pos
	for l.pos < len(l.input) && isDigit(l.input[l.pos]) {
		l.pos++
	}
	if l.pos+1 < len(l.input) && l.input[l.pos] == '.' && isDigit(l.input[l.pos+1]) {
		l.pos++
		for l.pos < len(l.input) && isDigit(l.input[l.pos]) {
			l.pos++
		}
		return l.tok(token.FLOAT, l.input[start:l.pos], start)
	}
	return l.tok(token.NUMBER, l.input[start:l.pos], start)
}

func (l *Lexer) matchPhrase() (phrase, int, bool) {
	in := l.input
next:
	for _, ph := range phrases {
		p := l.pos
		for i, w := range ph.words {
			if i > 0 {
				q := p
				for q < len(in) && (in[q] == ' ' || in[q] == '\t' || in[q] == '\r') {
					q++
				}
				if q == p {
					continue next
				}
				p = q
			}
			if p+len(w) > len(in) || !strings.EqualFold(in[p:p+len(w)], w) {
				continue next
			}
			p += len(w)
			if p < len(in) && isWord(in[p]) {
				continue next
			}
		}
		return ph, p, true
	}
	return phrase{}, 0, false
}

func (l *Lexer) skipWhitespace() {
	for l.pos < len(l.input) && (l.input[l.pos] == ' ' || l.input[l.pos] == '\t' || l.input[l.pos] == '\r') {
		l.pos++
	}
}

func (l *Lexer) readString() token.Token {
	start := l.pos
	startLine, startCol := l.line, l.pos-l.lineStart+1
	l.pos++
	var lit strings.Builder
	closed := false
	for l.pos < len(l.input) {
		ch := l.input[l.pos]
		if ch == '"' {
			l.pos++
			closed = true
			break
		}
		if ch == '\\' && l.pos+1 < len(l.input) {
			switch next := l.input[l.pos+1]; next {
			case 'n':
				lit.WriteByte('\n')
			case 't':
				lit.WriteByte('\t')
			case 'r':
				lit.WriteByte('\r')
			case '"':
				lit.WriteByte('"')
			case '\\':
				lit.WriteByte('\\')
			default:
				lit.WriteByte(next)
			}
			l.pos += 2
			continue
		}
		if ch == '\n' {
			l.line++
			l.lineStart = l.pos + 1
		}
		lit.WriteByte(ch)
		l.pos++
	}
	if !closed {
		return token.Token{
			Type:    token.ILLEGAL,
			Literal: "unterminated string",
			Line:    startLine,
			Col:     startCol,
			Span:    token.Span{Start: start, End: l.pos},
			Source:  l.source,
		}
	}
	return token.Token{
		Type:    token.STRING,
		Literal: lit.String(),
		Line:    startLine,
		Col:     startCol,
		Span:    token.Span{Start: start, End: l.pos},
		Source:  l.source,
	}
}
