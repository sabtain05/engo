package stdlib

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/sabtain05/engo/internal/object"
)

type DOMEventHandler func(handlerName string, event map[string]any) error

type DOMBridge interface {
	Select(selector string) (string, bool, error)
	SelectAll(selector string) ([]string, error)
	Create(tag string) (string, error)
	Append(parent, child string) error
	Remove(el string) error
	Clear(el string) error
	SetText(el, text string) error
	GetText(el string) (string, error)
	SetHTML(el, markup string) error
	GetValue(el string) (string, error)
	SetValue(el, value string) error
	SetAttr(el, name, value string) error
	GetAttr(el, name string) (string, bool, error)
	SetStyle(el, prop, value string) error
	AddClass(el, name string) error
	RemoveClass(el, name string) error
	ToggleClass(el, name string) (bool, error)
	On(el, event, handler string) error
	SetTitle(title string) error
	SetEventDispatcher(fn DOMEventHandler)
	Close()
}

func IsDOMBuiltin(name string) bool {
	return strings.HasPrefix(name, "dom.")
}

func fnDOMPlaceholder(args ...object.Object) (object.Object, error) {
	return nil, fmt.Errorf("DOM builtins require a browser WASM host or DOM bridge")
}

func CallDOM(name string, bridge DOMBridge, args ...object.Object) (object.Object, error) {
	if bridge == nil {
		return nil, fmt.Errorf("'%s' requires a browser WASM host or DOM bridge", name)
	}
	switch name {
	case "dom.select":
		sel, err := expectString("dom.select", args[0])
		if err != nil {
			return nil, err
		}
		id, ok, err := bridge.Select(sel)
		if err != nil {
			return nil, err
		}
		if !ok {
			return object.Nothing, nil
		}
		return &object.String{Value: id}, nil
	case "dom.select_all":
		sel, err := expectString("dom.select_all", args[0])
		if err != nil {
			return nil, err
		}
		ids, err := bridge.SelectAll(sel)
		if err != nil {
			return nil, err
		}
		elems := make([]object.Object, len(ids))
		for i, id := range ids {
			elems[i] = &object.String{Value: id}
		}
		return &object.List{Elements: elems}, nil
	case "dom.create":
		tag, err := expectString("dom.create", args[0])
		if err != nil {
			return nil, err
		}
		id, err := bridge.Create(tag)
		if err != nil {
			return nil, err
		}
		return &object.String{Value: id}, nil
	case "dom.append":
		parent, err := expectString("dom.append", args[0])
		if err != nil {
			return nil, err
		}
		child, err := expectString("dom.append", args[1])
		if err != nil {
			return nil, err
		}
		if err := bridge.Append(parent, child); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.remove":
		el, err := expectString("dom.remove", args[0])
		if err != nil {
			return nil, err
		}
		if err := bridge.Remove(el); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.clear":
		el, err := expectString("dom.clear", args[0])
		if err != nil {
			return nil, err
		}
		if err := bridge.Clear(el); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.set_text":
		el, err := expectString("dom.set_text", args[0])
		if err != nil {
			return nil, err
		}
		if err := bridge.SetText(el, object.Display(args[1])); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.get_text":
		el, err := expectString("dom.get_text", args[0])
		if err != nil {
			return nil, err
		}
		txt, err := bridge.GetText(el)
		if err != nil {
			return nil, err
		}
		return &object.String{Value: txt}, nil
	case "dom.set_html":
		el, err := expectString("dom.set_html", args[0])
		if err != nil {
			return nil, err
		}
		markup, err := expectString("dom.set_html", args[1])
		if err != nil {
			return nil, err
		}
		if err := bridge.SetHTML(el, markup); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.get_value":
		el, err := expectString("dom.get_value", args[0])
		if err != nil {
			return nil, err
		}
		val, err := bridge.GetValue(el)
		if err != nil {
			return nil, err
		}
		return &object.String{Value: val}, nil
	case "dom.set_value":
		el, err := expectString("dom.set_value", args[0])
		if err != nil {
			return nil, err
		}
		if err := bridge.SetValue(el, object.Display(args[1])); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.set_attr":
		el, err := expectString("dom.set_attr", args[0])
		if err != nil {
			return nil, err
		}
		attr, err := expectString("dom.set_attr", args[1])
		if err != nil {
			return nil, err
		}
		if err := bridge.SetAttr(el, attr, object.Display(args[2])); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.get_attr":
		el, err := expectString("dom.get_attr", args[0])
		if err != nil {
			return nil, err
		}
		attr, err := expectString("dom.get_attr", args[1])
		if err != nil {
			return nil, err
		}
		val, ok, err := bridge.GetAttr(el, attr)
		if err != nil {
			return nil, err
		}
		if !ok {
			return object.Nothing, nil
		}
		return &object.String{Value: val}, nil
	case "dom.set_style":
		el, err := expectString("dom.set_style", args[0])
		if err != nil {
			return nil, err
		}
		prop, err := expectString("dom.set_style", args[1])
		if err != nil {
			return nil, err
		}
		if err := bridge.SetStyle(el, prop, object.Display(args[2])); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.add_class":
		el, err := expectString("dom.add_class", args[0])
		if err != nil {
			return nil, err
		}
		cls, err := expectString("dom.add_class", args[1])
		if err != nil {
			return nil, err
		}
		if err := bridge.AddClass(el, cls); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.remove_class":
		el, err := expectString("dom.remove_class", args[0])
		if err != nil {
			return nil, err
		}
		cls, err := expectString("dom.remove_class", args[1])
		if err != nil {
			return nil, err
		}
		if err := bridge.RemoveClass(el, cls); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.toggle_class":
		el, err := expectString("dom.toggle_class", args[0])
		if err != nil {
			return nil, err
		}
		cls, err := expectString("dom.toggle_class", args[1])
		if err != nil {
			return nil, err
		}
		active, err := bridge.ToggleClass(el, cls)
		if err != nil {
			return nil, err
		}
		return object.FromBool(active), nil
	case "dom.on":
		el, err := expectString("dom.on", args[0])
		if err != nil {
			return nil, err
		}
		event, err := expectString("dom.on", args[1])
		if err != nil {
			return nil, err
		}
		handler, err := expectString("dom.on", args[2])
		if err != nil {
			return nil, err
		}
		if err := bridge.On(el, event, handler); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.set_title":
		title, err := expectString("dom.set_title", args[0])
		if err != nil {
			return nil, err
		}
		if err := bridge.SetTitle(title); err != nil {
			return nil, err
		}
		return object.Nothing, nil
	case "dom.render":
		target, err := expectString("dom.render", args[0])
		if err != nil {
			return nil, err
		}
		return renderDOMTree(bridge, target, args[1])
	default:
		return nil, fmt.Errorf("unknown DOM builtin '%s'", name)
	}
}

const maxDOMDepth = 64

func mapLookup(m *object.Map, key string) (object.Object, bool) {
	mk, _ := object.MakeMapKey(&object.String{Value: key})
	pair, ok := m.Pairs[mk]
	if !ok {
		return nil, false
	}
	return pair.Value, true
}

func renderDOMTree(bridge DOMBridge, target string, spec object.Object) (object.Object, error) {
	if err := bridge.Clear(target); err != nil {
		return nil, err
	}
	if list, ok := spec.(*object.List); ok {
		ids := make([]object.Object, 0, len(list.Elements))
		for _, item := range list.Elements {
			id, err := mountDOMNode(bridge, target, item, 0)
			if err != nil {
				return nil, err
			}
			if id != "" {
				ids = append(ids, &object.String{Value: id})
			}
		}
		return &object.List{Elements: ids}, nil
	}
	id, err := mountDOMNode(bridge, target, spec, 0)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return object.Nothing, nil
	}
	return &object.String{Value: id}, nil
}

func mountDOMNode(bridge DOMBridge, parent string, spec object.Object, depth int) (string, error) {
	if depth > maxDOMDepth {
		return "", fmt.Errorf("'dom.render' nesting depth exceeds %d", maxDOMDepth)
	}
	switch node := spec.(type) {
	case *object.String:
		span, err := bridge.Create("span")
		if err != nil {
			return "", err
		}
		if err := bridge.SetText(span, node.Value); err != nil {
			return "", err
		}
		if err := bridge.Append(parent, span); err != nil {
			return "", err
		}
		return span, nil
	case *object.Map:
		tagObj, ok := mapLookup(node, "tag")
		if !ok {
			return "", fmt.Errorf("'dom.render' element map requires a 'tag' key")
		}
		tag, err := expectString("dom.render", tagObj)
		if err != nil {
			return "", err
		}
		id, err := bridge.Create(tag)
		if err != nil {
			return "", err
		}
		if v, ok := mapLookup(node, "id"); ok {
			if err := bridge.SetAttr(id, "id", object.Display(v)); err != nil {
				return "", err
			}
		}
		if v, ok := mapLookup(node, "class"); ok {
			for _, cls := range strings.Fields(object.Display(v)) {
				if err := bridge.AddClass(id, cls); err != nil {
					return "", err
				}
			}
		}
		if v, ok := mapLookup(node, "attrs"); ok {
			attrs, err := expectMap("dom.render", v)
			if err != nil {
				return "", err
			}
			for _, pair := range attrs.Pairs {
				if err := bridge.SetAttr(id, object.Display(pair.Key), object.Display(pair.Value)); err != nil {
					return "", err
				}
			}
		}
		if v, ok := mapLookup(node, "style"); ok {
			styles, err := expectMap("dom.render", v)
			if err != nil {
				return "", err
			}
			for _, pair := range styles.Pairs {
				if err := bridge.SetStyle(id, object.Display(pair.Key), object.Display(pair.Value)); err != nil {
					return "", err
				}
			}
		}
		if v, ok := mapLookup(node, "text"); ok {
			if err := bridge.SetText(id, object.Display(v)); err != nil {
				return "", err
			}
		}
		if v, ok := mapLookup(node, "html"); ok {
			if err := bridge.SetHTML(id, object.Display(v)); err != nil {
				return "", err
			}
		}
		if v, ok := mapLookup(node, "value"); ok {
			if err := bridge.SetValue(id, object.Display(v)); err != nil {
				return "", err
			}
		}
		if v, ok := mapLookup(node, "on"); ok {
			events, err := expectMap("dom.render", v)
			if err != nil {
				return "", err
			}
			for _, pair := range events.Pairs {
				if err := bridge.On(id, object.Display(pair.Key), object.Display(pair.Value)); err != nil {
					return "", err
				}
			}
		}
		if v, ok := mapLookup(node, "children"); ok {
			children, err := expectList("dom.render", v)
			if err != nil {
				return "", err
			}
			for _, child := range children.Elements {
				if _, err := mountDOMNode(bridge, id, child, depth+1); err != nil {
					return "", err
				}
			}
		}
		if err := bridge.Append(parent, id); err != nil {
			return "", err
		}
		return id, nil
	default:
		return "", fmt.Errorf("'dom.render' expects an element map, list, or text, got %s", object.TypeName(spec))
	}
}
