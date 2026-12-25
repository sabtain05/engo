package token

import (
	"fmt"
	"strings"
)

type Span struct {
	Start int
	End   int
}

type Type string

const (
	ILLEGAL       Type = "ILLEGAL"
	EOF           Type = "EOF"
	DELIMITER     Type = "DELIMITER"
	CREATE_VAR    Type = "CREATE_VAR"
	IF_CONDITION  Type = "IF_CONDITION"
	ELSE_IF       Type = "ELSE_IF"
	ELSE          Type = "ELSE"
	LOOP_START    Type = "LOOP_START"
	LOOP_UNTIL    Type = "LOOP_UNTIL"
	FOR_EACH      Type = "FOR_EACH"
	TRY           Type = "TRY"
	ON_ERROR      Type = "ON_ERROR"
	END_TRY       Type = "END_TRY"
	RAISE         Type = "RAISE"
	END_BLOCK     Type = "END_BLOCK"
	END_CHECK     Type = "END_CHECK"
	END_REPEAT    Type = "END_REPEAT"
	END_EACH      Type = "END_EACH"
	SHOW          Type = "SHOW"
	ASK           Type = "ASK"
	USE           Type = "USE"
	ASSIGN        Type = "ASSIGN"
	DEFINE        Type = "DEFINE"
	END_DEFINE    Type = "END_DEFINE"
	GIVE_BACK     Type = "GIVE_BACK"
	CALL          Type = "CALL"
	IDENT         Type = "IDENT"
	NUMBER        Type = "NUMBER"
	FLOAT         Type = "FLOAT"
	STRING        Type = "STRING"
	TRUE          Type = "TRUE"
	FALSE         Type = "FALSE"
	NOTHING       Type = "NOTHING"
	PLUS          Type = "PLUS"
	MINUS         Type = "MINUS"
	MULTIPLY      Type = "MULTIPLY"
	DIVIDE        Type = "DIVIDE"
	MODULO        Type = "MODULO"
	EQUAL         Type = "EQUAL"
	NOT_EQUAL     Type = "NOT_EQUAL"
	GREATER_THAN  Type = "GREATER_THAN"
	LESS_THAN     Type = "LESS_THAN"
	GREATER_EQUAL Type = "GREATER_EQUAL"
	LESS_EQUAL    Type = "LESS_EQUAL"
	AND           Type = "AND"
	OR            Type = "OR"
	NOT           Type = "NOT"
	LPAREN        Type = "LPAREN"
	RPAREN        Type = "RPAREN"
	LBRACKET      Type = "LBRACKET"
	RBRACKET      Type = "RBRACKET"
	LBRACE        Type = "LBRACE"
	RBRACE        Type = "RBRACE"
	COMMA         Type = "COMMA"
	COLON         Type = "COLON"
	DOT           Type = "DOT"
)

type Token struct {
	Type    Type
	Literal string
	Line    int
	Col     int
	Span    Span
	Source  string
}

type PositionError struct {
	Line    int
	Col     int
	Span    Span
	Message string
	Cause   error
}

func NewPositionError(tok Token, message string, cause error) *PositionError {
	return &PositionError{
		Line:    tok.Line,
		Col:     tok.Col,
		Span:    tok.Span,
		Message: message,
		Cause:   cause,
	}
}

func (e *PositionError) Error() string {
	return fmt.Sprintf("line %d:%d: %s", e.Line, e.Col, e.Message)
}

func (e *PositionError) Unwrap() error {
	return e.Cause
}

var Phrases = map[string]Type{
	"create variable":    CREATE_VAR,
	"make dynamic field": CREATE_VAR,

	"check if":           IF_CONDITION,
	"in case that":       IF_CONDITION,
	"otherwise check if": ELSE_IF,
	"otherwise":          ELSE,

	"repeat while": LOOP_START,
	"repeat until": LOOP_UNTIL,
	"for each":     FOR_EACH,

	"try":      TRY,
	"on error": ON_ERROR,
	"end try":  END_TRY,
	"raise":    RAISE,

	"end check":  END_CHECK,
	"end repeat": END_REPEAT,
	"end each":   END_EACH,
	"stop here":  END_BLOCK,

	"show": SHOW,
	"ask":  ASK,
	"use":  USE,

	"define":     DEFINE,
	"end define": END_DEFINE,
	"give back":  GIVE_BACK,
	"call":       CALL,

	"set to": ASSIGN,
	"is now": ASSIGN,

	"plus":          PLUS,
	"added with":    PLUS,
	"minus":         MINUS,
	"subtracted by": MINUS,
	"times":         MULTIPLY,
	"multiplied by": MULTIPLY,
	"divided by":    DIVIDE,
	"modulo":        MODULO,
	"mod":           MODULO,

	"is equal to":                 EQUAL,
	"equals":                      EQUAL,
	"is not equal to":             NOT_EQUAL,
	"is greater than":             GREATER_THAN,
	"is less than":                LESS_THAN,
	"is greater than or equal to": GREATER_EQUAL,
	"is at least":                 GREATER_EQUAL,
	"is less than or equal to":    LESS_EQUAL,
	"is at most":                  LESS_EQUAL,

	"and": AND,
	"or":  OR,
	"not": NOT,

	"true":    TRUE,
	"false":   FALSE,
	"nothing": NOTHING,
}

func IsKeyword(text string) bool {
	_, ok := Phrases[strings.ToLower(text)]
	return ok
}
