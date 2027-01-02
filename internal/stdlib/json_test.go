package stdlib

import (
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/object"
)

func TestJSONParseAndStringify(t *testing.T) {
	parseFn, _, ok := Lookup("json.parse")
	if !ok {
		t.Fatal("json.parse builtin not registered")
	}
	stringifyFn, _, ok := Lookup("json.stringify")
	if !ok {
		t.Fatal("json.stringify builtin not registered")
	}
	payload := `{"age":42,"ok":true,"price":9.5,"tags":["a","b"],"empty":null,"html":"<a>&b"}`
	parsed, err := parseFn.Fn(&object.String{Value: payload})
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	m, ok := parsed.(*object.Map)
	if !ok {
		t.Fatalf("expected *object.Map, got %T", parsed)
	}
	ageKey, _ := object.MakeMapKey(&object.String{Value: "age"})
	if _, ok := m.Pairs[ageKey].Value.(*object.Integer); !ok {
		t.Fatalf("expected Integer for age, got %T", m.Pairs[ageKey].Value)
	}
	out, err := stringifyFn.Fn(parsed)
	if err != nil {
		t.Fatalf("unexpected stringify error: %v", err)
	}
	want := `{"age":42,"empty":null,"html":"<a>&b","ok":true,"price":9.5,"tags":["a","b"]}`
	if out.(*object.String).Value != want {
		t.Fatalf("got %s, want %s", out.(*object.String).Value, want)
	}
}

func TestJSONErrorsAndDepth(t *testing.T) {
	parseFn, _, _ := Lookup("json.parse")
	stringifyFn, _, _ := Lookup("json.stringify")
	if _, err := parseFn.Fn(&object.String{Value: "{bad"}); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if _, err := parseFn.Fn(&object.String{Value: "123 trailing"}); err == nil {
		t.Fatal("expected error for trailing JSON data")
	}
	deep := strings.Repeat("[", 80) + strings.Repeat("]", 80)
	if _, err := parseFn.Fn(&object.String{Value: deep}); err == nil {
		t.Fatal("expected error for excessive JSON nesting depth")
	}
	cyclic := &object.List{}
	cyclic.Elements = []object.Object{cyclic}
	if _, err := stringifyFn.Fn(cyclic); err == nil {
		t.Fatal("expected error for cyclic list stringify")
	}
	if !IsStdlibModule("json") {
		t.Fatal("expected json to be recognized as stdlib module")
	}
}
