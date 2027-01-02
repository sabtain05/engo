//go:build js && wasm

package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall/js"

	"github.com/sabtain05/engo/internal/stdlib"
)

type boundListener struct {
	el    js.Value
	event string
	fn    js.Func
}

type browserDOM struct {
	mu         sync.Mutex
	nextID     int
	handles    map[string]js.Value
	listeners  []boundListener
	dispatcher stdlib.DOMEventHandler
}

func newBrowserDOM() *browserDOM {
	return &browserDOM{
		handles: make(map[string]js.Value),
	}
}

func (d *browserDOM) document() (js.Value, error) {
	doc := js.Global().Get("document")
	if doc.IsUndefined() || doc.IsNull() {
		return js.Undefined(), fmt.Errorf("browser document is unavailable in this environment")
	}
	return doc, nil
}

func (d *browserDOM) register(el js.Value) string {
	d.nextID++
	id := "el-" + strconv.Itoa(d.nextID)
	d.handles[id] = el
	return id
}

func (d *browserDOM) resolve(ref string) (js.Value, error) {
	if el, ok := d.handles[ref]; ok {
		return el, nil
	}
	doc, err := d.document()
	if err != nil {
		return js.Undefined(), err
	}
	el := doc.Call("querySelector", ref)
	if el.IsNull() || el.IsUndefined() {
		return js.Undefined(), fmt.Errorf("DOM element %q not found", ref)
	}
	return el, nil
}

func (d *browserDOM) Select(selector string) (string, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	doc, err := d.document()
	if err != nil {
		return "", false, err
	}
	el := doc.Call("querySelector", selector)
	if el.IsNull() || el.IsUndefined() {
		return "", false, nil
	}
	return d.register(el), true, nil
}

func (d *browserDOM) SelectAll(selector string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	doc, err := d.document()
	if err != nil {
		return nil, err
	}
	nodes := doc.Call("querySelectorAll", selector)
	n := nodes.Length()
	ids := make([]string, n)
	for i := 0; i < n; i++ {
		ids[i] = d.register(nodes.Index(i))
	}
	return ids, nil
}

func (d *browserDOM) Create(tag string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	doc, err := d.document()
	if err != nil {
		return "", err
	}
	el := doc.Call("createElement", strings.TrimSpace(tag))
	return d.register(el), nil
}

func (d *browserDOM) Append(parent, child string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	p, err := d.resolve(parent)
	if err != nil {
		return err
	}
	c, err := d.resolve(child)
	if err != nil {
		return err
	}
	p.Call("appendChild", c)
	return nil
}

func (d *browserDOM) Remove(el string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Call("remove")
	return nil
}

func (d *browserDOM) Clear(el string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Set("innerHTML", "")
	return nil
}

func (d *browserDOM) SetText(el, text string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Set("textContent", text)
	return nil
}

func (d *browserDOM) GetText(el string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return "", err
	}
	return node.Get("textContent").String(), nil
}

func (d *browserDOM) SetHTML(el, markup string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Set("innerHTML", markup)
	return nil
}

func (d *browserDOM) GetValue(el string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return "", err
	}
	v := node.Get("value")
	if v.IsUndefined() || v.IsNull() {
		return "", nil
	}
	return v.String(), nil
}

func (d *browserDOM) SetValue(el, value string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Set("value", value)
	return nil
}

func (d *browserDOM) SetAttr(el, name, value string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Call("setAttribute", name, value)
	return nil
}

func (d *browserDOM) GetAttr(el, name string) (string, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return "", false, err
	}
	v := node.Call("getAttribute", name)
	if v.IsNull() || v.IsUndefined() {
		return "", false, nil
	}
	return v.String(), true, nil
}

func (d *browserDOM) SetStyle(el, prop, value string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Get("style").Call("setProperty", prop, value)
	return nil
}

func (d *browserDOM) AddClass(el, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Get("classList").Call("add", name)
	return nil
}

func (d *browserDOM) RemoveClass(el, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	node.Get("classList").Call("remove", name)
	return nil
}

func (d *browserDOM) ToggleClass(el, name string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return false, err
	}
	return node.Get("classList").Call("toggle", name).Bool(), nil
}

func (d *browserDOM) On(el, event, handler string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	node, err := d.resolve(el)
	if err != nil {
		return err
	}
	cb := js.FuncOf(func(_ js.Value, args []js.Value) any {
		payload := map[string]any{"type": event, "target": el}
		if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
			ev := args[0]
			if event == "submit" {
				ev.Call("preventDefault")
			}
			if k := ev.Get("key"); k.Type() == js.TypeString {
				payload["key"] = k.String()
			}
			if t := ev.Get("target"); !t.IsNull() && !t.IsUndefined() {
				if v := t.Get("value"); v.Type() == js.TypeString {
					payload["value"] = v.String()
				}
			}
		}
		d.mu.Lock()
		dispatcher := d.dispatcher
		d.mu.Unlock()
		if dispatcher != nil {
			if derr := dispatcher(handler, payload); derr != nil {
				js.Global().Get("console").Call("error", "Engo DOM handler error:", derr.Error())
			}
		}
		return nil
	})
	node.Call("addEventListener", event, cb)
	d.listeners = append(d.listeners, boundListener{el: node, event: event, fn: cb})
	return nil
}

func (d *browserDOM) SetTitle(title string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	doc, err := d.document()
	if err != nil {
		return err
	}
	doc.Set("title", title)
	return nil
}

func (d *browserDOM) SetEventDispatcher(fn stdlib.DOMEventHandler) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dispatcher = fn
}

func (d *browserDOM) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, l := range d.listeners {
		l.el.Call("removeEventListener", l.event, l.fn)
		l.fn.Release()
	}
	d.listeners = nil
	d.handles = make(map[string]js.Value)
	d.dispatcher = nil
}
