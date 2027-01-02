package stdlib

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/sabtain05/engo/internal/object"
)

const maxJSONDepth = 64

func fnJSONParse(args ...object.Object) (object.Object, error) {
	raw, err := expectString("json.parse", args[0])
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("'json.parse' invalid JSON: %v", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("'json.parse' unexpected trailing data")
	}
	return jsonToObject(parsed, 0)
}

func jsonToObject(v any, depth int) (object.Object, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("'json.parse' nesting depth exceeds %d", maxJSONDepth)
	}
	switch val := v.(type) {
	case nil:
		return object.Nothing, nil
	case bool:
		return object.FromBool(val), nil
	case string:
		return &object.String{Value: val}, nil
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return &object.Integer{Value: i}, nil
		}
		f, err := val.Float64()
		if err != nil {
			return nil, fmt.Errorf("'json.parse' invalid number %q", val)
		}
		return &object.Float{Value: f}, nil
	case []any:
		elems := make([]object.Object, len(val))
		for i, item := range val {
			elem, err := jsonToObject(item, depth+1)
			if err != nil {
				return nil, err
			}
			elems[i] = elem
		}
		return &object.List{Elements: elems}, nil
	case map[string]any:
		pairs := make(map[object.MapKey]object.MapPair, len(val))
		for k, item := range val {
			ko := &object.String{Value: k}
			mk, _ := object.MakeMapKey(ko)
			vo, err := jsonToObject(item, depth+1)
			if err != nil {
				return nil, err
			}
			pairs[mk] = object.MapPair{Key: ko, Value: vo}
		}
		return &object.Map{Pairs: pairs}, nil
	default:
		return nil, fmt.Errorf("'json.parse' unsupported JSON value %T", v)
	}
}

func fnJSONStringify(args ...object.Object) (object.Object, error) {
	val, err := objectToJSON(args[0], 0)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(val); err != nil {
		return nil, fmt.Errorf("'json.stringify' failed: %v", err)
	}
	return &object.String{Value: strings.TrimSuffix(buf.String(), "\n")}, nil
}

func objectToJSON(o object.Object, depth int) (any, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("'json.stringify' nesting depth exceeds %d", maxJSONDepth)
	}
	switch v := o.(type) {
	case nil, *object.Null:
		return nil, nil
	case *object.Boolean:
		return v.Value, nil
	case *object.Integer:
		return v.Value, nil
	case *object.Float:
		if math.IsNaN(v.Value) || math.IsInf(v.Value, 0) {
			return nil, fmt.Errorf("'json.stringify' cannot encode non-finite number")
		}
		return v.Value, nil
	case *object.String:
		return v.Value, nil
	case *object.List:
		out := make([]any, len(v.Elements))
		for i, el := range v.Elements {
			conv, err := objectToJSON(el, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = conv
		}
		return out, nil
	case *object.Map:
		out := make(map[string]any, len(v.Pairs))
		for _, pair := range v.Pairs {
			conv, err := objectToJSON(pair.Value, depth+1)
			if err != nil {
				return nil, err
			}
			out[object.Display(pair.Key)] = conv
		}
		return out, nil
	default:
		return nil, fmt.Errorf("'json.stringify' cannot encode %s", object.TypeName(o))
	}
}
