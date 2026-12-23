package stdlib

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/object"
)

func callBuiltin(t *testing.T, name string, args ...object.Object) (object.Object, error) {
	t.Helper()
	b, idx, ok := Lookup(name)
	if !ok {
		t.Fatalf("builtin %q not found", name)
	}
	if byIdx, ok := ByIndex(idx); !ok || byIdx != b {
		t.Fatalf("ByIndex(%d) mismatch for %q", idx, name)
	}
	return b.Fn(args...)
}

func TestLookupAndModules(t *testing.T) {
	if _, _, ok := Lookup("does_not_exist"); ok {
		t.Error("expected missing builtin")
	}
	if _, ok := ByIndex(-1); ok {
		t.Error("negative index must fail")
	}
	if _, ok := ByIndex(len(All)); ok {
		t.Error("out-of-range index must fail")
	}
	for _, mod := range []string{"math", "text", "time"} {
		if !IsStdlibModule(mod) {
			t.Errorf("%q should be stdlib module", mod)
		}
	}
	if IsStdlibModule("other") {
		t.Error("other should not be stdlib module")
	}
}

func TestMathBuiltins(t *testing.T) {
	got, err := callBuiltin(t, "math.abs", &object.Integer{Value: -9})
	if err != nil || got.Inspect() != "9" {
		t.Errorf("abs(-9) = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.floor", &object.Float{Value: 3.9})
	if err != nil || got.Inspect() != "3" {
		t.Errorf("floor = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.ceil", &object.Float{Value: 3.1})
	if err != nil || got.Inspect() != "4" {
		t.Errorf("ceil = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.round", &object.Float{Value: 3.5})
	if err != nil || got.Inspect() != "4" {
		t.Errorf("round = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.round_to", &object.Float{Value: 0.1 + 0.2}, &object.Integer{Value: 2})
	if err != nil || got.Inspect() != "0.3" {
		t.Errorf("round_to = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.format", &object.Float{Value: 0.1 + 0.2}, &object.Integer{Value: 2})
	if err != nil || object.Display(got) != "0.30" {
		t.Errorf("format = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.sqrt", &object.Integer{Value: 16})
	if err != nil || got.Inspect() != "4.0" {
		t.Errorf("sqrt = %v, %v", got, err)
	}
	if _, err := callBuiltin(t, "math.sqrt", &object.Integer{Value: -1}); err == nil {
		t.Error("sqrt(-1) should error")
	}
	got, err = callBuiltin(t, "math.pow", &object.Integer{Value: 2}, &object.Integer{Value: 10})
	if err != nil || got.Inspect() != "1024.0" {
		t.Errorf("pow = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.min", &object.Integer{Value: 5}, &object.Integer{Value: 2})
	if err != nil || got.Inspect() != "2" {
		t.Errorf("min = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.max", &object.Integer{Value: 5}, &object.Integer{Value: 2})
	if err != nil || got.Inspect() != "5" {
		t.Errorf("max = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "math.pi")
	if err != nil || !strings.HasPrefix(got.Inspect(), "3.14159") {
		t.Errorf("pi = %v, %v", got, err)
	}
}

func TestTextBuiltins(t *testing.T) {
	got, err := callBuiltin(t, "text.upper", &object.String{Value: "engo"})
	if err != nil || object.Display(got) != "ENGO" {
		t.Errorf("upper = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "text.lower", &object.String{Value: "ENGO"})
	if err != nil || object.Display(got) != "engo" {
		t.Errorf("lower = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "text.trim", &object.String{Value: "  hi \t\n"})
	if err != nil || object.Display(got) != "hi" {
		t.Errorf("trim = %v, %v", got, err)
	}
	parts, err := callBuiltin(t, "text.split", &object.String{Value: "a,b,c"}, &object.String{Value: ","})
	if err != nil || parts.Inspect() != `["a", "b", "c"]` {
		t.Errorf("split = %v, %v", parts, err)
	}
	joined, err := callBuiltin(t, "text.join", parts, &object.String{Value: "-"})
	if err != nil || object.Display(joined) != "a-b-c" {
		t.Errorf("join = %v, %v", joined, err)
	}
	got, err = callBuiltin(t, "text.replace", &object.String{Value: "foo bar foo"}, &object.String{Value: "foo"}, &object.String{Value: "baz"})
	if err != nil || object.Display(got) != "baz bar baz" {
		t.Errorf("replace = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "text.starts_with", &object.String{Value: "hello"}, &object.String{Value: "he"})
	if err != nil || got != object.True {
		t.Errorf("starts_with = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "text.ends_with", &object.String{Value: "hello"}, &object.String{Value: "lo"})
	if err != nil || got != object.True {
		t.Errorf("ends_with = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "text.index_of", &object.String{Value: "hello"}, &object.String{Value: "ll"})
	if err != nil || got.Inspect() != "2" {
		t.Errorf("index_of = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "text.repeat", &object.String{Value: "ab"}, &object.Integer{Value: 3})
	if err != nil || object.Display(got) != "ababab" {
		t.Errorf("repeat = %v, %v", got, err)
	}
	got, err = callBuiltin(t, "text.chars", &object.String{Value: "hi"})
	if err != nil || got.Inspect() != `["h", "i"]` {
		t.Errorf("chars = %v, %v", got, err)
	}
}

func TestTimeAndFileBuiltins(t *testing.T) {
	now, err := callBuiltin(t, "time.now")
	if err != nil || now.(*object.Integer).Value <= 0 {
		t.Errorf("time.now = %v, %v", now, err)
	}
	ms, err := callBuiltin(t, "time.now_ms")
	if err != nil || ms.(*object.Integer).Value <= 0 {
		t.Errorf("time.now_ms = %v, %v", ms, err)
	}
	formatted, err := callBuiltin(t, "time.format", &object.Integer{Value: 0}, &object.String{Value: "date"})
	if err != nil || object.Display(formatted) != "1970-01-01" {
		t.Errorf("time.format = %v, %v", formatted, err)
	}
	if _, err := callBuiltin(t, "time.sleep", &object.Integer{Value: 0}); err != nil {
		t.Errorf("time.sleep(0): %v", err)
	}
	if _, err := callBuiltin(t, "time.sleep", &object.Integer{Value: -1}); err == nil {
		t.Error("negative sleep should error")
	}

	p := filepath.Join(t.TempDir(), "note.txt")
	exists, err := callBuiltin(t, "file_exists", &object.String{Value: p})
	if err != nil || exists != object.False {
		t.Errorf("file_exists before write = %v, %v", exists, err)
	}
	if _, err := callBuiltin(t, "write_file", &object.String{Value: p}, &object.String{Value: "hello"}); err != nil {
		t.Fatalf("write_file: %v", err)
	}
	if _, err := callBuiltin(t, "append_file", &object.String{Value: p}, &object.String{Value: " world"}); err != nil {
		t.Fatalf("append_file: %v", err)
	}
	content, err := callBuiltin(t, "read_file", &object.String{Value: p})
	if err != nil || object.Display(content) != "hello world" {
		t.Errorf("read_file = %v, %v", content, err)
	}
	exists, err = callBuiltin(t, "file_exists", &object.String{Value: p})
	if err != nil || exists != object.True {
		t.Errorf("file_exists after write = %v, %v", exists, err)
	}
}
