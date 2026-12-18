package object

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

const DefaultMaxTextLen = 10_000_000

var (
	ErrDivideByZero = errors.New("division by zero is prohibited")
	ErrOverflow     = errors.New("number too large")
	ErrTextTooLong  = errors.New("text exceeds maximum length")
)

var arithVerb = map[string]string{
	"+": "add", "-": "subtract", "*": "multiply", "/": "divide", "%": "take the remainder of",
}

func Arith(op string, l, r Object) (Object, error) {
	return ArithWithMaxText(op, l, r, DefaultMaxTextLen)
}

func ArithWithMaxText(op string, l, r Object, maxText int) (Object, error) {
	if maxText <= 0 {
		maxText = DefaultMaxTextLen
	}
	if op == "+" {
		if ll, ok := l.(*List); ok {
			if rl, ok := r.(*List); ok {
				combined := make([]Object, 0, len(ll.Elements)+len(rl.Elements))
				combined = append(combined, ll.Elements...)
				combined = append(combined, rl.Elements...)
				return &List{Elements: combined}, nil
			}
		}
		_, ls := l.(*String)
		_, rs := r.(*String)
		if (ls || rs) && l.Type() != NULL && r.Type() != NULL {
			a := Display(l)
			b := Display(r)
			if len(a)+len(b) > maxText {
				return nil, fmt.Errorf("%w (%d bytes)", ErrTextTooLong, maxText)
			}
			return &String{Value: a + b}, nil
		}
	}

	li, lInt := l.(*Integer)
	ri, rInt := r.(*Integer)
	if lInt && rInt {
		return intArith(op, li.Value, ri.Value)
	}

	lf, lok := toFloat(l)
	rf, rok := toFloat(r)
	if !lok || !rok {
		return nil, fmt.Errorf("cannot %s %s and %s", arithVerb[op], TypeName(l), TypeName(r))
	}
	return floatArith(op, lf, rf)
}

func toFloat(o Object) (float64, bool) {
	switch v := o.(type) {
	case *Integer:
		return float64(v.Value), true
	case *Float:
		return v.Value, true
	}
	return 0, false
}

func intArith(op string, a, b int64) (Object, error) {
	switch op {
	case "+":
		c := a + b
		if (c > a) != (b > 0) {
			return nil, ErrOverflow
		}
		return &Integer{Value: c}, nil
	case "-":
		c := a - b
		if (c < a) != (b > 0) {
			return nil, ErrOverflow
		}
		return &Integer{Value: c}, nil
	case "*":
		if a == 0 || b == 0 {
			return &Integer{Value: 0}, nil
		}
		c := a * b
		if (a == -1 && b == math.MinInt64) || (b == -1 && a == math.MinInt64) || c/b != a {
			return nil, ErrOverflow
		}
		return &Integer{Value: c}, nil
	case "/":
		if b == 0 {
			return nil, ErrDivideByZero
		}
		if a == math.MinInt64 && b == -1 {
			return nil, ErrOverflow
		}
		if a%b == 0 {
			return &Integer{Value: a / b}, nil
		}
		return &Float{Value: float64(a) / float64(b)}, nil
	case "%":
		if b == 0 {
			return nil, ErrDivideByZero
		}
		if b == -1 {
			return &Integer{Value: 0}, nil
		}
		r := a % b
		if r != 0 && (r < 0) != (b < 0) {
			r += b
		}
		return &Integer{Value: r}, nil
	}
	return nil, fmt.Errorf("unknown operator %q", op)
}

func floatArith(op string, a, b float64) (Object, error) {
	var r float64
	switch op {
	case "+":
		r = a + b
	case "-":
		r = a - b
	case "*":
		r = a * b
	case "/":
		if b == 0 {
			return nil, ErrDivideByZero
		}
		r = a / b
	case "%":
		if b == 0 {
			return nil, ErrDivideByZero
		}
		r = math.Mod(a, b)
		if r != 0 && (r < 0) != (b < 0) {
			r += b
		}
	default:
		return nil, fmt.Errorf("unknown operator %q", op)
	}
	if math.IsInf(r, 0) || math.IsNaN(r) {
		return nil, ErrOverflow
	}
	return &Float{Value: r}, nil
}

func Compare(op string, l, r Object) (Object, error) {
	switch op {
	case "==":
		return FromBool(equal(l, r, 0)), nil
	case "!=":
		return FromBool(!equal(l, r, 0)), nil
	}

	var c int
	switch {
	case isNumber(l) && isNumber(r):
		li, lInt := l.(*Integer)
		ri, rInt := r.(*Integer)
		if lInt && rInt {
			c = cmpInt(li.Value, ri.Value)
		} else {
			lf, _ := toFloat(l)
			rf, _ := toFloat(r)
			c = cmpFloat(lf, rf)
		}
	case l.Type() == STRING && r.Type() == STRING:
		c = strings.Compare(l.(*String).Value, r.(*String).Value)
	default:
		return nil, fmt.Errorf("cannot compare %s with %s", TypeName(l), TypeName(r))
	}

	switch op {
	case "<":
		return FromBool(c < 0), nil
	case ">":
		return FromBool(c > 0), nil
	case "<=":
		return FromBool(c <= 0), nil
	case ">=":
		return FromBool(c >= 0), nil
	}
	return nil, fmt.Errorf("unknown operator %q", op)
}

func isNumber(o Object) bool {
	switch o.(type) {
	case *Integer, *Float:
		return true
	}
	return false
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func Equal(l, r Object) bool {
	return equal(l, r, 0)
}

func equal(l, r Object, depth int) bool {
	if depth > 64 {
		return l == r
	}
	if isNumber(l) && isNumber(r) {
		li, lInt := l.(*Integer)
		ri, rInt := r.(*Integer)
		if lInt && rInt {
			return li.Value == ri.Value
		}
		lf, _ := toFloat(l)
		rf, _ := toFloat(r)
		return lf == rf
	}
	switch lv := l.(type) {
	case *String:
		rv, ok := r.(*String)
		return ok && lv.Value == rv.Value
	case *Boolean:
		rv, ok := r.(*Boolean)
		return ok && lv.Value == rv.Value
	case *Null:
		_, ok := r.(*Null)
		return ok
	case *List:
		rv, ok := r.(*List)
		if !ok || len(lv.Elements) != len(rv.Elements) {
			return false
		}
		if lv == rv {
			return true
		}
		for i := range lv.Elements {
			if !equal(lv.Elements[i], rv.Elements[i], depth+1) {
				return false
			}
		}
		return true
	case *Map:
		rv, ok := r.(*Map)
		if !ok || len(lv.Pairs) != len(rv.Pairs) {
			return false
		}
		if lv == rv {
			return true
		}
		for k, lp := range lv.Pairs {
			rp, exists := rv.Pairs[k]
			if !exists || !equal(lp.Value, rp.Value, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

func Negate(o Object) (Object, error) {
	switch v := o.(type) {
	case *Integer:
		if v.Value == math.MinInt64 {
			return nil, ErrOverflow
		}
		return &Integer{Value: -v.Value}, nil
	case *Float:
		return &Float{Value: -v.Value}, nil
	}
	return nil, fmt.Errorf("cannot negate %s", TypeName(o))
}

func Not(o Object) Object { return FromBool(!IsTruthy(o)) }

func Index(target, idx Object) (Object, error) {
	switch t := target.(type) {
	case *List:
		i, ok := idx.(*Integer)
		if !ok {
			return nil, fmt.Errorf("list index must be a whole number, not %s", TypeName(idx))
		}
		if i.Value < 0 || int(i.Value) >= len(t.Elements) {
			return nil, fmt.Errorf("index %d is out of range (length %d)", i.Value, len(t.Elements))
		}
		return t.Elements[i.Value], nil
	case *Map:
		key, err := MakeMapKey(idx)
		if err != nil {
			return nil, err
		}
		pair, ok := t.Pairs[key]
		if !ok {
			return nil, fmt.Errorf("key %s not found in map", idx.Inspect())
		}
		return pair.Value, nil
	case *String:
		i, ok := idx.(*Integer)
		if !ok {
			return nil, fmt.Errorf("text index must be a whole number, not %s", TypeName(idx))
		}
		runes := []rune(t.Value)
		if i.Value < 0 || int(i.Value) >= len(runes) {
			return nil, fmt.Errorf("index %d is out of range (length %d)", i.Value, len(runes))
		}
		return &String{Value: string(runes[i.Value])}, nil
	}
	return nil, fmt.Errorf("cannot index %s with %s", TypeName(target), TypeName(idx))
}

func SetIndex(target, idx, val Object) error {
	switch t := target.(type) {
	case *List:
		i, ok := idx.(*Integer)
		if !ok {
			return fmt.Errorf("list index must be a whole number, not %s", TypeName(idx))
		}
		if i.Value < 0 || int(i.Value) >= len(t.Elements) {
			return fmt.Errorf("index %d is out of range (length %d)", i.Value, len(t.Elements))
		}
		t.Elements[i.Value] = val
		return nil
	case *Map:
		key, err := MakeMapKey(idx)
		if err != nil {
			return err
		}
		t.Pairs[key] = MapPair{Key: idx, Value: val}
		return nil
	}
	return fmt.Errorf("cannot assign into %s", TypeName(target))
}

func IterableItems(o Object) ([]Object, error) {
	switch v := o.(type) {
	case *List:
		items := make([]Object, len(v.Elements))
		copy(items, v.Elements)
		return items, nil
	case *String:
		runes := []rune(v.Value)
		items := make([]Object, len(runes))
		for i, r := range runes {
			items[i] = &String{Value: string(r)}
		}
		return items, nil
	case *Map:
		keys := v.SortedKeys()
		items := make([]Object, len(keys))
		for i, k := range keys {
			items[i] = v.Pairs[k].Key
		}
		return items, nil
	}
	return nil, fmt.Errorf("cannot loop over %s with 'for each'", TypeName(o))
}
