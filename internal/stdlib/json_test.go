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
