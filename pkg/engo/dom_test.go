package engo_test

import (
	"strings"
	"testing"

	"github.com/sabtain05/engo/pkg/engo"
)

func TestDOMImperativeAPIs(t *testing.T) {
	src := `
		use "dom".
		call dom.set_title with "Engo UI".
		create variable named box set to call dom.create with "section".
		call dom.set_attr with box and "id" and "panel".
		call dom.add_class with box and "card".
		call dom.add_class with box and "active".
		call dom.remove_class with box and "active".
		create variable named toggled set to call dom.toggle_class with box and "highlight".
		call dom.set_style with box and "color" and "green".
		create variable named inp set to call dom.create with "input".
		call dom.set_value with inp and "hello".
		create variable named got_val set to call dom.get_value with inp.
		create variable named p set to call dom.create with "p".
		call dom.set_text with p and "Hi <Engo>".
		create variable named got_txt set to call dom.get_text with p.
		call dom.append with box and p.
		call dom.append with box and inp.
		call dom.append with "#app" and box.
		create variable named found set to call dom.select with "#panel".
		create variable named all_p set to call dom.select_all with "p".
		create variable named attr_id set to call dom.get_attr with found and "id".
		create variable named badge set to call dom.create with "span".
		call dom.set_html with badge and "<b>ok</b>".
		call dom.append with box and badge.
		call dom.remove with inp.
		show call to_text with toggled plus "|" plus got_val plus "|" plus got_txt plus "|" plus attr_id plus "|" plus call to_text with call length with all_p.
	`
	dom := engo.NewMemoryDOM()
	app, err := engo.Mount(src, engo.DefaultSandboxOptions().WithDOM(dom))
	if err != nil {
		t.Fatalf("mount failed: %v", err)
	}
	defer app.Close()
	if dom.Title() != "Engo UI" {
		t.Fatalf("got title %q, want Engo UI", dom.Title())
	}
	wantOut := "true|hello|Hi <Engo>|panel|1\n"
	if app.Output() != wantOut {
		t.Fatalf("got output %q, want %q", app.Output(), wantOut)
	}
	markup := app.HTML()
	if !strings.Contains(markup, `class="card highlight"`) || !strings.Contains(markup, `style="color:green"`) {
		t.Fatalf("unexpected SSR markup: %s", markup)
	}
	if !strings.Contains(markup, "Hi &lt;Engo&gt;") || !strings.Contains(markup, "<b>ok</b>") || strings.Contains(markup, "<input") {
		t.Fatalf("unexpected content in SSR markup: %s", markup)
	}
}

func TestDOMReactiveRenderAndEvents(t *testing.T) {
	src := `
		use "dom".
		create variable named count set to 0.
		create variable named last_event set to "".
		define render_ui.
			call dom.render with "#app" and {"tag": "div", "class": "counter", "children": [
				{"tag": "h2", "id": "count", "text": "Count: " plus call to_text with count},
				{"tag": "button", "id": "inc", "text": "+1", "on": {"click": "increment"}},
				{"tag": "input", "id": "name", "on": {"input": "on_name"}}
			]}.
		end define.
		define increment.
			count is now count plus 1.
			call render_ui.
		end define.
		define on_name with ev.
			last_event is now ev["type"] plus ":" plus ev["value"].
		end define.
		define add_delta with n.
			count is now count plus n.
			call render_ui.
			give back count.
		end define.
		call render_ui.
	`
	app, err := engo.Mount(src, engo.DefaultSandboxOptions().WithMemoryDOM())
	if err != nil {
		t.Fatalf("mount failed: %v", err)
	}
	defer app.Close()
	if !strings.Contains(app.HTML(), "Count: 0") {
		t.Fatalf("expected initial Count: 0, got %s", app.HTML())
	}
	if err := app.Dispatch("#inc", "click", nil); err != nil {
		t.Fatalf("click dispatch failed: %v", err)
	}
	if !strings.Contains(app.HTML(), "Count: 1") {
		t.Fatalf("expected Count: 1 after click, got %s", app.HTML())
	}
	if err := app.Dispatch("#name", "input", map[string]any{"value": "Ada"}); err != nil {
		t.Fatalf("input dispatch failed: %v", err)
	}
	if app.Globals()["last_event"] != "input:Ada" {
		t.Fatalf("got last_event %v, want input:Ada", app.Globals()["last_event"])
	}
	ret, err := app.Call("add_delta", 4)
	if err != nil {
		t.Fatalf("App.Call failed: %v", err)
	}
	if ret != int64(5) || !strings.Contains(app.HTML(), "Count: 5") {
		t.Fatalf("got ret=%v html=%s", ret, app.HTML())
	}
}
