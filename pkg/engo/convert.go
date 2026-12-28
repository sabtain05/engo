package engo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"

	"github.com/sabtain05/engo/internal/object"
)

// toObject converts an arbitrary Go value (primitives, slices, maps, json.Number,
// or JSON-serializable structs) into an internal Engo runtime object.
func toObject(v any) (object.Object, error) {
	if v == nil {
		return object.Nothing, nil
	}
	switch val := v.(type) {
	case object.Object:
		return val, nil
	case bool:
		return object.FromBool(val), nil
	case string:
		return &object.String{Value: val}, nil
	case int:
		return &object.Integer{Value: int64(val)}, nil
	case int8:
		return &object.Integer{Value: int64(val)}, nil
	case int16:
		return &object.Integer{Value: int64(val)}, nil
	case int32:
		return &object.Integer{Value: int64(val)}, nil
	case int64:
		return &object.Integer{Value: val}, nil
	case uint:
		if uint64(val) > math.MaxInt64 {
			return nil, fmt.Errorf("engo: unsigned integer %d overflows int64", val)
		}
		return &object.Integer{Value: int64(val)}, nil
	case uint8:
		return &object.Integer{Value: int64(val)}, nil
	case uint16:
		return &object.Integer{Value: int64(val)}, nil
	case uint32:
		return &object.Integer{Value: int64(val)}, nil
	case uint64:
		if val > math.MaxInt64 {
			return nil, fmt.Errorf("engo: unsigned integer %d overflows int64", val)
		}
		return &object.Integer{Value: int64(val)}, nil
	case float32:
		return &object.Float{Value: float64(val)}, nil
	case float64:
		return &object.Float{Value: val}, nil
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return &object.Integer{Value: i}, nil
		}
		f, err := val.Float64()
		if err != nil {
			return nil, fmt.Errorf("engo: invalid json.Number %q: %w", val, err)
		}
		return &object.Float{Value: f}, nil
	case []any:
		elems := make([]object.Object, len(val))
		for i, item := range val {
			o, err := toObject(item)
			if err != nil {
				return nil, err
			}
			elems[i] = o
		}
		return &object.List{Elements: elems}, nil
	case map[string]any:
		pairs := make(map[object.MapKey]object.MapPair, len(val))
		for k, item := range val {
			ko := &object.String{Value: k}
			mk, _ := object.MakeMapKey(ko)
			vo, err := toObject(item)
			if err != nil {
				return nil, err
			}
			pairs[mk] = object.MapPair{Key: ko, Value: vo}
		}
		return &object.Map{Pairs: pairs}, nil
	}

	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return object.Nothing, nil
		}
		return toObject(rv.Elem().Interface())
	case reflect.Slice, reflect.Array:
		n := rv.Len()
		elems := make([]object.Object, n)
		for i := 0; i < n; i++ {
			o, err := toObject(rv.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			elems[i] = o
		}
		return &object.List{Elements: elems}, nil
	case reflect.Map:
		pairs := make(map[object.MapKey]object.MapPair, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			ko, err := toObject(iter.Key().Interface())
			if err != nil {
				return nil, err
			}
			mk, err := object.MakeMapKey(ko)
			if err != nil {
				return nil, fmt.Errorf("engo: %w", err)
			}
			vo, err := toObject(iter.Value().Interface())
			if err != nil {
				return nil, err
			}
			pairs[mk] = object.MapPair{Key: ko, Value: vo}
		}
		return &object.Map{Pairs: pairs}, nil
	case reflect.Struct:
		// Marshal structs via encoding/json so json struct tags, omitempty,
		// and custom json.Marshaler implementations work seamlessly.
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("engo: cannot convert %T: %w", v, err)
		}
		decoded, err := decodeJSONValue(raw)
		if err != nil {
			return nil, err
		}
		return toObject(decoded)
	case reflect.String:
		return &object.String{Value: rv.String()}, nil
	case reflect.Bool:
		return object.FromBool(rv.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return &object.Integer{Value: rv.Int()}, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := rv.Uint()
		if u > math.MaxInt64 {
			return nil, fmt.Errorf("engo: unsigned integer %d overflows int64", u)
		}
		return &object.Integer{Value: int64(u)}, nil
	case reflect.Float32, reflect.Float64:
		return &object.Float{Value: rv.Float()}, nil
	}

	return nil, fmt.Errorf("engo: unsupported Go value type %T", v)
}

func fromObject(o object.Object) any {
	return fromObjectSeen(o, map[uintptr]bool{})
}

func fromObjectSeen(o object.Object, seen map[uintptr]bool) any {
	switch v := o.(type) {
	case nil, *object.Null:
		return nil
	case *object.Integer:
		return v.Value
	case *object.Float:
		return v.Value
	case *object.String:
		return v.Value
	case *object.Boolean:
		return v.Value
	case *object.List:
		ptr := reflect.ValueOf(v).Pointer()
		if seen[ptr] {
			return nil
		}
		seen[ptr] = true
		defer delete(seen, ptr)
		out := make([]any, len(v.Elements))
		for i, el := range v.Elements {
			out[i] = fromObjectSeen(el, seen)
		}
		return out
	case *object.Map:
		ptr := reflect.ValueOf(v).Pointer()
		if seen[ptr] {
			return nil
		}
		seen[ptr] = true
		defer delete(seen, ptr)
		out := make(map[string]any, len(v.Pairs))
		for _, k := range v.SortedKeys() {
			pair := v.Pairs[k]
			out[object.Display(pair.Key)] = fromObjectSeen(pair.Value, seen)
		}
		return out
	default:
		return o.Inspect()
	}
}

func decodeJSONValue(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var val any
	if err := dec.Decode(&val); err != nil {
		return nil, fmt.Errorf("engo: invalid JSON: %w", err)
	}
	return val, nil
}
