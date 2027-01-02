package stdlib

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sabtain05/engo/internal/object"
)

type Builtin struct {
	Name   string
	Params []string
	Fn     func(args ...object.Object) (object.Object, error)
}

var All = []*Builtin{
	{Name: "length", Params: []string{"value"}, Fn: fnLength},
	{Name: "push", Params: []string{"list", "item"}, Fn: fnPush},
	{Name: "pop", Params: []string{"list"}, Fn: fnPop},
	{Name: "remove", Params: []string{"list", "index"}, Fn: fnRemove},
	{Name: "slice", Params: []string{"value", "start", "end"}, Fn: fnSlice},
	{Name: "contains", Params: []string{"container", "item"}, Fn: fnContains},
	{Name: "keys", Params: []string{"map"}, Fn: fnKeys},
	{Name: "values", Params: []string{"map"}, Fn: fnValues},
	{Name: "has_key", Params: []string{"map", "key"}, Fn: fnHasKey},
	{Name: "get", Params: []string{"map", "key", "fallback"}, Fn: fnGet},
	{Name: "delete", Params: []string{"map", "key"}, Fn: fnDelete},
	{Name: "range", Params: []string{"start", "end"}, Fn: fnRange},
	{Name: "type_of", Params: []string{"value"}, Fn: fnTypeOf},
	{Name: "to_text", Params: []string{"value"}, Fn: fnToText},
	{Name: "to_number", Params: []string{"value"}, Fn: fnToNumber},
	{Name: "read_file", Params: []string{"path"}, Fn: fnReadFile},
	{Name: "write_file", Params: []string{"path", "content"}, Fn: fnWriteFile},
	{Name: "append_file", Params: []string{"path", "content"}, Fn: fnAppendFile},
	{Name: "file_exists", Params: []string{"path"}, Fn: fnFileExists},

	{Name: "math.abs", Params: []string{"x"}, Fn: fnMathAbs},
	{Name: "math.floor", Params: []string{"x"}, Fn: fnMathFloor},
	{Name: "math.ceil", Params: []string{"x"}, Fn: fnMathCeil},
	{Name: "math.round", Params: []string{"x"}, Fn: fnMathRound},
	{Name: "math.round_to", Params: []string{"x", "places"}, Fn: fnMathRoundTo},
	{Name: "math.format", Params: []string{"x", "places"}, Fn: fnMathFormat},
	{Name: "math.sqrt", Params: []string{"x"}, Fn: fnMathSqrt},
	{Name: "math.pow", Params: []string{"base", "exp"}, Fn: fnMathPow},
	{Name: "math.min", Params: []string{"a", "b"}, Fn: fnMathMin},
	{Name: "math.max", Params: []string{"a", "b"}, Fn: fnMathMax},
	{Name: "math.pi", Params: nil, Fn: fnMathPi},

	{Name: "text.upper", Params: []string{"s"}, Fn: fnTextUpper},
	{Name: "text.lower", Params: []string{"s"}, Fn: fnTextLower},
	{Name: "text.trim", Params: []string{"s"}, Fn: fnTextTrim},
	{Name: "text.split", Params: []string{"s", "sep"}, Fn: fnTextSplit},
	{Name: "text.join", Params: []string{"list", "sep"}, Fn: fnTextJoin},
	{Name: "text.replace", Params: []string{"s", "old", "new"}, Fn: fnTextReplace},
	{Name: "text.starts_with", Params: []string{"s", "prefix"}, Fn: fnTextStartsWith},
	{Name: "text.ends_with", Params: []string{"s", "suffix"}, Fn: fnTextEndsWith},
	{Name: "text.index_of", Params: []string{"s", "sub"}, Fn: fnTextIndexOf},
	{Name: "text.repeat", Params: []string{"s", "count"}, Fn: fnTextRepeat},
	{Name: "text.chars", Params: []string{"s"}, Fn: fnTextChars},

	{Name: "time.now", Params: nil, Fn: fnTimeNow},
	{Name: "time.now_ms", Params: nil, Fn: fnTimeNowMs},
	{Name: "time.format", Params: []string{"timestamp", "layout"}, Fn: fnTimeFormat},
	{Name: "time.sleep", Params: []string{"ms"}, Fn: fnTimeSleep},

	{Name: "sys.args", Params: nil, Fn: fnSysArgs},
	{Name: "sys.env", Params: []string{"key"}, Fn: fnSysEnv},
	{Name: "sys.read_line", Params: nil, Fn: fnSysReadLine},
	{Name: "sys.exit", Params: []string{"code"}, Fn: fnSysExit},

	{Name: "json.parse", Params: []string{"s"}, Fn: fnJSONParse},
	{Name: "json.stringify", Params: []string{"value"}, Fn: fnJSONStringify},

	{Name: "dom.select", Params: []string{"selector"}, Fn: fnDOMPlaceholder},
	{Name: "dom.select_all", Params: []string{"selector"}, Fn: fnDOMPlaceholder},
	{Name: "dom.create", Params: []string{"tag"}, Fn: fnDOMPlaceholder},
	{Name: "dom.append", Params: []string{"parent", "child"}, Fn: fnDOMPlaceholder},
	{Name: "dom.remove", Params: []string{"element"}, Fn: fnDOMPlaceholder},
	{Name: "dom.clear", Params: []string{"element"}, Fn: fnDOMPlaceholder},
	{Name: "dom.set_text", Params: []string{"element", "text"}, Fn: fnDOMPlaceholder},
	{Name: "dom.get_text", Params: []string{"element"}, Fn: fnDOMPlaceholder},
	{Name: "dom.set_html", Params: []string{"element", "html"}, Fn: fnDOMPlaceholder},
	{Name: "dom.get_value", Params: []string{"element"}, Fn: fnDOMPlaceholder},
	{Name: "dom.set_value", Params: []string{"element", "value"}, Fn: fnDOMPlaceholder},
	{Name: "dom.set_attr", Params: []string{"element", "name", "value"}, Fn: fnDOMPlaceholder},
	{Name: "dom.get_attr", Params: []string{"element", "name"}, Fn: fnDOMPlaceholder},
	{Name: "dom.set_style", Params: []string{"element", "property", "value"}, Fn: fnDOMPlaceholder},
	{Name: "dom.add_class", Params: []string{"element", "class_name"}, Fn: fnDOMPlaceholder},
	{Name: "dom.remove_class", Params: []string{"element", "class_name"}, Fn: fnDOMPlaceholder},
	{Name: "dom.toggle_class", Params: []string{"element", "class_name"}, Fn: fnDOMPlaceholder},
	{Name: "dom.on", Params: []string{"element", "event", "handler"}, Fn: fnDOMPlaceholder},
	{Name: "dom.set_title", Params: []string{"title"}, Fn: fnDOMPlaceholder},
	{Name: "dom.render", Params: []string{"target", "spec"}, Fn: fnDOMPlaceholder},
}

var byName = func() map[string]int {
	m := make(map[string]int, len(All))
	for i, b := range All {
		m[b.Name] = i
	}
	return m
}()

func Lookup(name string) (*Builtin, int, bool) {
	idx, ok := byName[name]
	if !ok {
		return nil, -1, false
	}
	return All[idx], idx, true
}

func ByIndex(idx int) (*Builtin, bool) {
	if idx < 0 || idx >= len(All) {
		return nil, false
	}
	return All[idx], true
}

func IsStdlibModule(name string) bool {
	switch name {
	case "math", "text", "time", "sys", "json", "dom":
		return true
	}
	return false
}

func expectList(fn string, o object.Object) (*object.List, error) {
	l, ok := o.(*object.List)
	if !ok {
		return nil, fmt.Errorf("'%s' expects a list, got %s", fn, object.TypeName(o))
	}
	return l, nil
}

func expectMap(fn string, o object.Object) (*object.Map, error) {
	m, ok := o.(*object.Map)
	if !ok {
		return nil, fmt.Errorf("'%s' expects a map, got %s", fn, object.TypeName(o))
	}
	return m, nil
}

func expectString(fn string, o object.Object) (string, error) {
	s, ok := o.(*object.String)
	if !ok {
		return "", fmt.Errorf("'%s' expects text, got %s", fn, object.TypeName(o))
	}
	return s.Value, nil
}

func expectInt(fn string, o object.Object) (int64, error) {
	i, ok := o.(*object.Integer)
	if !ok {
		return 0, fmt.Errorf("'%s' expects a whole number, got %s", fn, object.TypeName(o))
	}
	return i.Value, nil
}

func expectFloat(fn string, o object.Object) (float64, error) {
	switch v := o.(type) {
	case *object.Integer:
		return float64(v.Value), nil
	case *object.Float:
		return v.Value, nil
	}
	return 0, fmt.Errorf("'%s' expects a number, got %s", fn, object.TypeName(o))
}

func fnLength(args ...object.Object) (object.Object, error) {
	switch v := args[0].(type) {
	case *object.List:
		return &object.Integer{Value: int64(len(v.Elements))}, nil
	case *object.Map:
		return &object.Integer{Value: int64(len(v.Pairs))}, nil
	case *object.String:
		return &object.Integer{Value: int64(utf8.RuneCountInString(v.Value))}, nil
	}
	return nil, fmt.Errorf("'length' expects a list, map, or text, got %s", object.TypeName(args[0]))
}

func fnPush(args ...object.Object) (object.Object, error) {
	l, err := expectList("push", args[0])
	if err != nil {
		return nil, err
	}
	l.Elements = append(l.Elements, args[1])
	return l, nil
}

func fnPop(args ...object.Object) (object.Object, error) {
	l, err := expectList("pop", args[0])
	if err != nil {
		return nil, err
	}
	if len(l.Elements) == 0 {
		return nil, fmt.Errorf("cannot pop from an empty list")
	}
	last := l.Elements[len(l.Elements)-1]
	l.Elements = l.Elements[:len(l.Elements)-1]
	return last, nil
}

func fnRemove(args ...object.Object) (object.Object, error) {
	l, err := expectList("remove", args[0])
	if err != nil {
		return nil, err
	}
	idx, err := expectInt("remove", args[1])
	if err != nil {
		return nil, err
	}
	if idx < 0 || int(idx) >= len(l.Elements) {
		return nil, fmt.Errorf("index %d is out of range (length %d)", idx, len(l.Elements))
	}
	removed := l.Elements[idx]
	l.Elements = append(l.Elements[:idx], l.Elements[idx+1:]...)
	return removed, nil
}

func fnSlice(args ...object.Object) (object.Object, error) {
	start, err := expectInt("slice", args[1])
	if err != nil {
		return nil, err
	}
	end, err := expectInt("slice", args[2])
	if err != nil {
		return nil, err
	}
	switch v := args[0].(type) {
	case *object.List:
		n := int64(len(v.Elements))
		if start < 0 || end < start || end > n {
			return nil, fmt.Errorf("slice bounds [%d:%d] out of range (length %d)", start, end, n)
		}
		out := make([]object.Object, end-start)
		copy(out, v.Elements[start:end])
		return &object.List{Elements: out}, nil
	case *object.String:
		runes := []rune(v.Value)
		n := int64(len(runes))
		if start < 0 || end < start || end > n {
			return nil, fmt.Errorf("slice bounds [%d:%d] out of range (length %d)", start, end, n)
		}
		return &object.String{Value: string(runes[start:end])}, nil
	}
	return nil, fmt.Errorf("'slice' expects a list or text, got %s", object.TypeName(args[0]))
}

func fnContains(args ...object.Object) (object.Object, error) {
	switch c := args[0].(type) {
	case *object.List:
		for _, el := range c.Elements {
			if object.Equal(el, args[1]) {
				return object.True, nil
			}
		}
		return object.False, nil
	case *object.Map:
		key, err := object.MakeMapKey(args[1])
		if err != nil {
			return object.False, nil
		}
		_, ok := c.Pairs[key]
		return object.FromBool(ok), nil
	case *object.String:
		sub, err := expectString("contains", args[1])
		if err != nil {
			return nil, err
		}
		return object.FromBool(strings.Contains(c.Value, sub)), nil
	}
	return nil, fmt.Errorf("'contains' expects a list, map, or text, got %s", object.TypeName(args[0]))
}

func fnKeys(args ...object.Object) (object.Object, error) {
	m, err := expectMap("keys", args[0])
	if err != nil {
		return nil, err
	}
	ks := m.SortedKeys()
	out := make([]object.Object, len(ks))
	for i, k := range ks {
		out[i] = m.Pairs[k].Key
	}
	return &object.List{Elements: out}, nil
}

func fnValues(args ...object.Object) (object.Object, error) {
	m, err := expectMap("values", args[0])
	if err != nil {
		return nil, err
	}
	ks := m.SortedKeys()
	out := make([]object.Object, len(ks))
	for i, k := range ks {
		out[i] = m.Pairs[k].Value
	}
	return &object.List{Elements: out}, nil
}

func fnHasKey(args ...object.Object) (object.Object, error) {
	m, err := expectMap("has_key", args[0])
	if err != nil {
		return nil, err
	}
	key, err := object.MakeMapKey(args[1])
	if err != nil {
		return nil, err
	}
	_, ok := m.Pairs[key]
	return object.FromBool(ok), nil
}

func fnGet(args ...object.Object) (object.Object, error) {
	m, err := expectMap("get", args[0])
	if err != nil {
		return nil, err
	}
	key, err := object.MakeMapKey(args[1])
	if err != nil {
		return nil, err
	}
	pair, ok := m.Pairs[key]
	if !ok {
		return args[2], nil
	}
	return pair.Value, nil
}

func fnDelete(args ...object.Object) (object.Object, error) {
	m, err := expectMap("delete", args[0])
	if err != nil {
		return nil, err
	}
	key, err := object.MakeMapKey(args[1])
	if err != nil {
		return nil, err
	}
	_, ok := m.Pairs[key]
	if ok {
		delete(m.Pairs, key)
	}
	return object.FromBool(ok), nil
}

func fnRange(args ...object.Object) (object.Object, error) {
	start, err := expectInt("range", args[0])
	if err != nil {
		return nil, err
	}
	end, err := expectInt("range", args[1])
	if err != nil {
		return nil, err
	}
	if start >= end {
		return &object.List{Elements: []object.Object{}}, nil
	}
	const maxRange = 1_000_000
	if end-start > maxRange {
		return nil, fmt.Errorf("range size %d exceeds limit %d", end-start, maxRange)
	}
	out := make([]object.Object, end-start)
	for i := start; i < end; i++ {
		out[i-start] = &object.Integer{Value: i}
	}
	return &object.List{Elements: out}, nil
}

func fnTypeOf(args ...object.Object) (object.Object, error) {
	return &object.String{Value: object.TypeName(args[0])}, nil
}

func fnToText(args ...object.Object) (object.Object, error) {
	return &object.String{Value: object.Display(args[0])}, nil
}

func fnToNumber(args ...object.Object) (object.Object, error) {
	switch v := args[0].(type) {
	case *object.Integer, *object.Float:
		return v, nil
	case *object.String:
		s := strings.TrimSpace(v.Value)
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return &object.Integer{Value: i}, nil
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return &object.Float{Value: f}, nil
		}
		return nil, fmt.Errorf("cannot convert %q to a number", v.Value)
	}
	return nil, fmt.Errorf("cannot convert %s to a number", object.TypeName(args[0]))
}

func fnReadFile(args ...object.Object) (object.Object, error) {
	return CallFileIO("read_file", IOPolicy{}, args...)
}

func fnWriteFile(args ...object.Object) (object.Object, error) {
	return CallFileIO("write_file", IOPolicy{}, args...)
}

func fnAppendFile(args ...object.Object) (object.Object, error) {
	return CallFileIO("append_file", IOPolicy{}, args...)
}

func fnFileExists(args ...object.Object) (object.Object, error) {
	return CallFileIO("file_exists", IOPolicy{}, args...)
}

func fnMathAbs(args ...object.Object) (object.Object, error) {
	switch v := args[0].(type) {
	case *object.Integer:
		if v.Value == math.MinInt64 {
			return nil, object.ErrOverflow
		}
		if v.Value < 0 {
			return &object.Integer{Value: -v.Value}, nil
		}
		return v, nil
	case *object.Float:
		return &object.Float{Value: math.Abs(v.Value)}, nil
	}
	return nil, fmt.Errorf("'math.abs' expects a number, got %s", object.TypeName(args[0]))
}

func fnMathFloor(args ...object.Object) (object.Object, error) {
	switch v := args[0].(type) {
	case *object.Integer:
		return v, nil
	case *object.Float:
		f := math.Floor(v.Value)
		if f > float64(math.MaxInt64) || f < float64(math.MinInt64) {
			return nil, object.ErrOverflow
		}
		return &object.Integer{Value: int64(f)}, nil
	}
	return nil, fmt.Errorf("'math.floor' expects a number, got %s", object.TypeName(args[0]))
}

func fnMathCeil(args ...object.Object) (object.Object, error) {
	switch v := args[0].(type) {
	case *object.Integer:
		return v, nil
	case *object.Float:
		f := math.Ceil(v.Value)
		if f > float64(math.MaxInt64) || f < float64(math.MinInt64) {
			return nil, object.ErrOverflow
		}
		return &object.Integer{Value: int64(f)}, nil
	}
	return nil, fmt.Errorf("'math.ceil' expects a number, got %s", object.TypeName(args[0]))
}

func fnMathRound(args ...object.Object) (object.Object, error) {
	switch v := args[0].(type) {
	case *object.Integer:
		return v, nil
	case *object.Float:
		f := math.Round(v.Value)
		if f > float64(math.MaxInt64) || f < float64(math.MinInt64) {
			return nil, object.ErrOverflow
		}
		return &object.Integer{Value: int64(f)}, nil
	}
	return nil, fmt.Errorf("'math.round' expects a number, got %s", object.TypeName(args[0]))
}

func fnMathRoundTo(args ...object.Object) (object.Object, error) {
	x, err := expectFloat("math.round_to", args[0])
	if err != nil {
		return nil, err
	}
	places, err := expectInt("math.round_to", args[1])
	if err != nil {
		return nil, err
	}
	if places < 0 || places > 15 {
		return nil, fmt.Errorf("'math.round_to' places must be between 0 and 15, got %d", places)
	}
	pow := math.Pow(10, float64(places))
	r := math.Round(x*pow) / pow
	if r == 0 {
		r = 0
	}
	return &object.Float{Value: r}, nil
}

func fnMathFormat(args ...object.Object) (object.Object, error) {
	x, err := expectFloat("math.format", args[0])
	if err != nil {
		return nil, err
	}
	places, err := expectInt("math.format", args[1])
	if err != nil {
		return nil, err
	}
	if places < 0 || places > 15 {
		return nil, fmt.Errorf("'math.format' places must be between 0 and 15, got %d", places)
	}
	return &object.String{Value: strconv.FormatFloat(x, 'f', int(places), 64)}, nil
}

func fnMathSqrt(args ...object.Object) (object.Object, error) {
	x, err := expectFloat("math.sqrt", args[0])
	if err != nil {
		return nil, err
	}
	if x < 0 {
		return nil, fmt.Errorf("cannot take the square root of a negative number")
	}
	return &object.Float{Value: math.Sqrt(x)}, nil
}

func fnMathPow(args ...object.Object) (object.Object, error) {
	base, err := expectFloat("math.pow", args[0])
	if err != nil {
		return nil, err
	}
	exp, err := expectFloat("math.pow", args[1])
	if err != nil {
		return nil, err
	}
	r := math.Pow(base, exp)
	if math.IsInf(r, 0) || math.IsNaN(r) {
		return nil, object.ErrOverflow
	}
	return &object.Float{Value: r}, nil
}

func fnMathMin(args ...object.Object) (object.Object, error) {
	res, err := object.Compare("<=", args[0], args[1])
	if err != nil {
		return nil, err
	}
	if res.(*object.Boolean).Value {
		return args[0], nil
	}
	return args[1], nil
}

func fnMathMax(args ...object.Object) (object.Object, error) {
	res, err := object.Compare(">=", args[0], args[1])
	if err != nil {
		return nil, err
	}
	if res.(*object.Boolean).Value {
		return args[0], nil
	}
	return args[1], nil
}

func fnMathPi(args ...object.Object) (object.Object, error) {
	return &object.Float{Value: math.Pi}, nil
}

func fnTextUpper(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.upper", args[0])
	if err != nil {
		return nil, err
	}
	return &object.String{Value: strings.ToUpper(s)}, nil
}

func fnTextLower(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.lower", args[0])
	if err != nil {
		return nil, err
	}
	return &object.String{Value: strings.ToLower(s)}, nil
}

func fnTextTrim(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.trim", args[0])
	if err != nil {
		return nil, err
	}
	return &object.String{Value: strings.TrimSpace(s)}, nil
}

func fnTextSplit(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.split", args[0])
	if err != nil {
		return nil, err
	}
	sep, err := expectString("text.split", args[1])
	if err != nil {
		return nil, err
	}
	parts := strings.Split(s, sep)
	out := make([]object.Object, len(parts))
	for i, p := range parts {
		out[i] = &object.String{Value: p}
	}
	return &object.List{Elements: out}, nil
}

func fnTextJoin(args ...object.Object) (object.Object, error) {
	l, err := expectList("text.join", args[0])
	if err != nil {
		return nil, err
	}
	sep, err := expectString("text.join", args[1])
	if err != nil {
		return nil, err
	}
	parts := make([]string, len(l.Elements))
	for i, el := range l.Elements {
		parts[i] = object.Display(el)
	}
	return &object.String{Value: strings.Join(parts, sep)}, nil
}

func fnTextReplace(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.replace", args[0])
	if err != nil {
		return nil, err
	}
	oldStr, err := expectString("text.replace", args[1])
	if err != nil {
		return nil, err
	}
	newStr, err := expectString("text.replace", args[2])
	if err != nil {
		return nil, err
	}
	return &object.String{Value: strings.ReplaceAll(s, oldStr, newStr)}, nil
}

func fnTextStartsWith(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.starts_with", args[0])
	if err != nil {
		return nil, err
	}
	prefix, err := expectString("text.starts_with", args[1])
	if err != nil {
		return nil, err
	}
	return object.FromBool(strings.HasPrefix(s, prefix)), nil
}

func fnTextEndsWith(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.ends_with", args[0])
	if err != nil {
		return nil, err
	}
	suffix, err := expectString("text.ends_with", args[1])
	if err != nil {
		return nil, err
	}
	return object.FromBool(strings.HasSuffix(s, suffix)), nil
}

func fnTextIndexOf(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.index_of", args[0])
	if err != nil {
		return nil, err
	}
	sub, err := expectString("text.index_of", args[1])
	if err != nil {
		return nil, err
	}
	byteIdx := strings.Index(s, sub)
	if byteIdx < 0 {
		return &object.Integer{Value: -1}, nil
	}
	return &object.Integer{Value: int64(utf8.RuneCountInString(s[:byteIdx]))}, nil
}

func fnTextRepeat(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.repeat", args[0])
	if err != nil {
		return nil, err
	}
	count, err := expectInt("text.repeat", args[1])
	if err != nil {
		return nil, err
	}
	if count < 0 {
		return nil, fmt.Errorf("'text.repeat' count cannot be negative")
	}
	const maxLen = 10_000_000
	if int64(len(s))*count > maxLen {
		return nil, fmt.Errorf("'text.repeat' result exceeds maximum length")
	}
	return &object.String{Value: strings.Repeat(s, int(count))}, nil
}

func fnTextChars(args ...object.Object) (object.Object, error) {
	s, err := expectString("text.chars", args[0])
	if err != nil {
		return nil, err
	}
	runes := []rune(s)
	out := make([]object.Object, len(runes))
	for i, r := range runes {
		out[i] = &object.String{Value: string(r)}
	}
	return &object.List{Elements: out}, nil
}

func fnTimeNow(args ...object.Object) (object.Object, error) {
	return &object.Integer{Value: time.Now().Unix()}, nil
}

func fnTimeNowMs(args ...object.Object) (object.Object, error) {
	return &object.Integer{Value: time.Now().UnixMilli()}, nil
}

func fnTimeFormat(args ...object.Object) (object.Object, error) {
	ts, err := expectInt("time.format", args[0])
	if err != nil {
		return nil, err
	}
	layout, err := expectString("time.format", args[1])
	if err != nil {
		return nil, err
	}
	switch layout {
	case "date":
		layout = "2006-01-02"
	case "datetime":
		layout = "2006-01-02 15:04:05"
	case "rfc3339":
		layout = time.RFC3339
	}
	return &object.String{Value: time.Unix(ts, 0).UTC().Format(layout)}, nil
}

func fnTimeSleep(args ...object.Object) (object.Object, error) {
	ms, err := expectInt("time.sleep", args[0])
	if err != nil {
		return nil, err
	}
	if ms < 0 || ms > 60_000 {
		return nil, fmt.Errorf("'time.sleep' expects 0 to 60000 milliseconds, got %d", ms)
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
	return object.Nothing, nil
}

func fnSysArgs(args ...object.Object) (object.Object, error) {
	out := make([]object.Object, 0)
	if len(os.Args) > 1 {
		for _, a := range os.Args[1:] {
			out = append(out, &object.String{Value: a})
		}
	}
	return &object.List{Elements: out}, nil
}

func fnSysEnv(args ...object.Object) (object.Object, error) {
	key, err := expectString("sys.env", args[0])
	if err != nil {
		return nil, err
	}
	return &object.String{Value: os.Getenv(key)}, nil
}

func fnSysReadLine(args ...object.Object) (object.Object, error) {
	return &object.String{Value: ""}, nil
}

func fnSysExit(args ...object.Object) (object.Object, error) {
	code, err := expectInt("sys.exit", args[0])
	if err != nil {
		return nil, err
	}
	if code < 0 || code > 255 {
		return nil, fmt.Errorf("'sys.exit' expects an exit code between 0 and 255, got %d", code)
	}
	return object.Nothing, nil
}
