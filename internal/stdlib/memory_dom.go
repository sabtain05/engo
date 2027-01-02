package stdlib

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type memoryNode struct {
	id        string
	tag       string
	text      string
	rawHTML   string
	value     string
	attrs     map[string]string
	styles    map[string]string
	classes   []string
	listeners map[string][]string
	children  []*memoryNode
	parent    *memoryNode
}

type MemoryDOM struct {
	mu         sync.Mutex
	nextID     int
	title      string
	root       *memoryNode
	byID       map[string]*memoryNode
	dispatcher DOMEventHandler
}

func NewMemoryDOM() *MemoryDOM {
	d := &MemoryDOM{
		byID: make(map[string]*memoryNode),
	}
	d.root = d.allocNode("body")
	app := d.allocNode("div")
	app.attrs["id"] = "app"
	d.appendNode(d.root, app)
	return d
}

func (d *MemoryDOM) allocNode(tag string) *memoryNode {
	d.nextID++
	id := "el-" + strconv.Itoa(d.nextID)
	n := &memoryNode{
		id:        id,
		tag:       strings.ToLower(tag),
		attrs:     make(map[string]string),
		styles:    make(map[string]string),
		listeners: make(map[string][]string),
	}
	d.byID[id] = n
	return n
}

func (d *MemoryDOM) appendNode(parent, child *memoryNode) {
	d.detachNode(child)
	child.parent = parent
	parent.children = append(parent.children, child)
}

func (d *MemoryDOM) detachNode(n *memoryNode) {
	if n.parent == nil {
		return
	}
	p := n.parent
	for i, c := range p.children {
		if c == n {
			p.children = append(p.children[:i], p.children[i+1:]...)
			break
		}
	}
	n.parent = nil
}

func (d *MemoryDOM) resolve(ref string) (*memoryNode, error) {
	if n, ok := d.byID[ref]; ok {
		return n, nil
	}
	matches := d.matchAll(d.root, strings.TrimSpace(ref))
	if len(matches) == 0 {
		return nil, fmt.Errorf("DOM element %q not found", ref)
	}
	return matches[0], nil
}

func (d *MemoryDOM) matchAll(cur *memoryNode, sel string) []*memoryNode {
	var out []*memoryNode
	if matchesSelector(cur, sel) {
		out = append(out, cur)
	}
	for _, c := range cur.children {
		out = append(out, d.matchAll(c, sel)...)
	}
	return out
}

func matchesSelector(n *memoryNode, sel string) bool {
	if sel == "" {
		return false
	}
	if strings.HasPrefix(sel, "#") {
		return n.attrs["id"] == sel[1:]
	}
	if strings.HasPrefix(sel, ".") {
		want := sel[1:]
		for _, c := range n.classes {
			if c == want {
				return true
			}
		}
		return false
	}
	return n.tag == strings.ToLower(sel)
}

func (d *MemoryDOM) Select(selector string) (string, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	matches := d.matchAll(d.root, strings.TrimSpace(selector))
	if len(matches) == 0 {
		return "", false, nil
	}
	return matches[0].id, true, nil
}

func (d *MemoryDOM) SelectAll(selector string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	matches := d.matchAll(d.root, strings.TrimSpace(selector))
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.id
	}
	return ids, nil
}

func (d *MemoryDOM) Create(tag string) (string, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "", fmt.Errorf("DOM element tag cannot be empty")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.allocNode(tag).id, nil
}

func (d *MemoryDOM) Append(parent, child string) error {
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
	d.appendNode(p, c)
	return nil
}

func (d *MemoryDOM) Remove(el string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	d.detachNode(n)
	return nil
}

func (d *MemoryDOM) Clear(el string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	for _, c := range n.children {
		c.parent = nil
	}
	n.children = nil
	n.text = ""
	n.rawHTML = ""
	return nil
}

func (d *MemoryDOM) SetText(el, text string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	n.text = text
	n.rawHTML = ""
	n.children = nil
	return nil
}

func (d *MemoryDOM) GetText(el string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return "", err
	}
	return collectNodeText(n), nil
}

func collectNodeText(n *memoryNode) string {
	if len(n.children) == 0 {
		return n.text
	}
	var b strings.Builder
	b.WriteString(n.text)
	for _, c := range n.children {
		b.WriteString(collectNodeText(c))
	}
	return b.String()
}

func (d *MemoryDOM) SetHTML(el, markup string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	n.rawHTML = markup
	n.text = ""
	n.children = nil
	return nil
}

func (d *MemoryDOM) GetValue(el string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return "", err
	}
	return n.value, nil
}

func (d *MemoryDOM) SetValue(el, value string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	n.value = value
	return nil
}

func (d *MemoryDOM) SetAttr(el, name, value string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	n.attrs[name] = value
	if name == "value" {
		n.value = value
	}
	return nil
}

func (d *MemoryDOM) GetAttr(el, name string) (string, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return "", false, err
	}
	v, ok := n.attrs[name]
	return v, ok, nil
}

func (d *MemoryDOM) SetStyle(el, prop, value string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	n.styles[prop] = value
	return nil
}

func (d *MemoryDOM) AddClass(el, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	for _, c := range n.classes {
		if c == name {
			return nil
		}
	}
	n.classes = append(n.classes, name)
	return nil
}

func (d *MemoryDOM) RemoveClass(el, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	for i, c := range n.classes {
		if c == name {
			n.classes = append(n.classes[:i], n.classes[i+1:]...)
			return nil
		}
	}
	return nil
}

func (d *MemoryDOM) ToggleClass(el, name string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return false, err
	}
	for i, c := range n.classes {
		if c == name {
			n.classes = append(n.classes[:i], n.classes[i+1:]...)
			return false, nil
		}
	}
	n.classes = append(n.classes, name)
	return true, nil
}

func (d *MemoryDOM) On(el, event, handler string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.resolve(el)
	if err != nil {
		return err
	}
	n.listeners[event] = append(n.listeners[event], handler)
	return nil
}

func (d *MemoryDOM) SetTitle(title string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.title = title
	return nil
}

func (d *MemoryDOM) Title() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.title
}

func (d *MemoryDOM) SetEventDispatcher(fn DOMEventHandler) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dispatcher = fn
}

func (d *MemoryDOM) Dispatch(elOrSelector, event string, payload map[string]any) error {
	d.mu.Lock()
	n, err := d.resolve(elOrSelector)
	if err != nil {
		d.mu.Unlock()
		return err
	}
	handlers := append([]string(nil), n.listeners[event]...)
	dispatcher := d.dispatcher
	ev := map[string]any{"type": event, "target": n.id, "value": n.value}
	for k, v := range payload {
		ev[k] = v
	}
	d.mu.Unlock()
	if dispatcher == nil {
		return nil
	}
	for _, h := range handlers {
		if err := dispatcher(h, ev); err != nil {
			return err
		}
	}
	return nil
}

func (d *MemoryDOM) HTML() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var b strings.Builder
	for _, c := range d.root.children {
		writeNodeHTML(&b, c)
	}
	return b.String()
}

func writeNodeHTML(b *strings.Builder, n *memoryNode) {
	b.WriteByte('<')
	b.WriteString(n.tag)
	if len(n.classes) > 0 {
		b.WriteString(` class="`)
		b.WriteString(html.EscapeString(strings.Join(n.classes, " ")))
		b.WriteByte('"')
	}
	if len(n.styles) > 0 {
		keys := make([]string, 0, len(n.styles))
		for k := range n.styles {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + ":" + n.styles[k]
		}
		b.WriteString(` style="`)
		b.WriteString(html.EscapeString(strings.Join(parts, ";")))
		b.WriteByte('"')
	}
	if len(n.attrs) > 0 {
		keys := make([]string, 0, len(n.attrs))
		for k := range n.attrs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteByte(' ')
			b.WriteString(k)
			b.WriteString(`="`)
			b.WriteString(html.EscapeString(n.attrs[k]))
			b.WriteByte('"')
		}
	}
	b.WriteByte('>')
	if n.rawHTML != "" {
		b.WriteString(n.rawHTML)
	} else {
		b.WriteString(html.EscapeString(n.text))
		for _, c := range n.children {
			writeNodeHTML(b, c)
		}
	}
	b.WriteString("</")
	b.WriteString(n.tag)
	b.WriteByte('>')
}

func (d *MemoryDOM) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dispatcher = nil
}
