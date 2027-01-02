package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/version"
)

func frame(payload string) string {
	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(payload), payload)
}

func readAllResponses(t *testing.T, data []byte) []rpcMessage {
	t.Helper()
	r := bufio.NewReader(bytes.NewReader(data))
	srv := &Server{in: r}
	var out []rpcMessage
	for {
		raw, err := srv.readMessage()
		if err != nil {
			break
		}
		var m rpcMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("invalid json response: %v", err)
		}
		out = append(out, m)
	}
	return out
}

func diagnosticsForSource(t *testing.T, text string) []diagnostic {
	t.Helper()
	var output bytes.Buffer
	srv := NewServer(strings.NewReader(""), &output)
	srv.publishDiagnostics("file:///test.eng", text)
	msgs := readAllResponses(t, output.Bytes())
	if len(msgs) != 1 || msgs[0].Method != "textDocument/publishDiagnostics" {
		t.Fatalf("expected one publishDiagnostics notification, got %#v", msgs)
	}
	var params struct {
		Diagnostics []diagnostic `json:"diagnostics"`
	}
	if err := json.Unmarshal(msgs[0].Params, &params); err != nil {
		t.Fatalf("invalid diagnostics params: %v", err)
	}
	return params.Diagnostics
}

func TestDiagnosticsPointAtEOF(t *testing.T) {
	diagnostics := diagnosticsForSource(t, "show")
	if len(diagnostics) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(diagnostics))
	}
	want := lspRange{Start: position{Line: 0, Character: 4}, End: position{Line: 0, Character: 4}}
	if diagnostics[0].Range != want {
		t.Errorf("range = %#v, want %#v", diagnostics[0].Range, want)
	}
}

func TestDiagnosticsPreserveMultipleErrors(t *testing.T) {
	diagnostics := diagnosticsForSource(t, "show .\nshow .")
	if len(diagnostics) != 2 {
		t.Fatalf("got %d diagnostics, want 2", len(diagnostics))
	}
	for i, wantLine := range []int{0, 1} {
		if got := diagnostics[i].Range.Start.Line; got != wantLine {
			t.Errorf("diagnostic %d starts on line %d, want %d", i, got, wantLine)
		}
	}
}

func TestDiagnosticsUseCompilerSpan(t *testing.T) {
	text := "create variable named x set to 1.\ncreate variable named x set to 2."
	diagnostics := diagnosticsForSource(t, text)
	if len(diagnostics) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(diagnostics))
	}
	start := strings.LastIndex(text, "create variable")
	want := lspRange{
		Start: position{Line: 1, Character: 0},
		End:   position{Line: 1, Character: len("create variable")},
	}
	if diagnostics[0].Range != want {
		t.Errorf("range = %#v, want %#v (token byte offset %d)", diagnostics[0].Range, want, start)
	}
}

func TestDiagnosticsUseUTF16Columns(t *testing.T) {
	diagnostics := diagnosticsForSource(t, "show \"😀\" show 1.")
	if len(diagnostics) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(diagnostics))
	}
	want := lspRange{Start: position{Line: 0, Character: 10}, End: position{Line: 0, Character: 14}}
	if diagnostics[0].Range != want {
		t.Errorf("range = %#v, want %#v", diagnostics[0].Range, want)
	}
}

func TestLSPInitializeDiagnosticsHoverAndDefinition(t *testing.T) {
	var input strings.Builder
	input.WriteString(frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	input.WriteString(frame(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///test.eng","text":"check if true. show \"unclosed\"."}}}`))
	input.WriteString(frame(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///test.eng"},"contentChanges":[{"text":"use \"math\".\ndefine double with x.\n  give back x times 2.\nend define.\nshow call math.sqrt with 16.\nshow call double with 5."}]}}`))
	input.WriteString(frame(`{"jsonrpc":"2.0","id":2,"method":"textDocument/hover","params":{"textDocument":{"uri":"file:///test.eng"},"position":{"line":4,"character":15}}}`))
	input.WriteString(frame(`{"jsonrpc":"2.0","id":3,"method":"textDocument/definition","params":{"textDocument":{"uri":"file:///test.eng"},"position":{"line":5,"character":12}}}`))
	input.WriteString(frame(`{"jsonrpc":"2.0","id":4,"method":"shutdown"}`))
	input.WriteString(frame(`{"jsonrpc":"2.0","method":"exit"}`))

	var output bytes.Buffer
	srv := NewServer(strings.NewReader(input.String()), &output)
	if err := srv.Run(); err != nil {
		t.Fatalf("server returned error: %v", err)
	}
	msgs := readAllResponses(t, output.Bytes())
	if len(msgs) < 5 {
		t.Fatalf("expected at least 5 messages, got %d", len(msgs))
	}

	var sawErrorDiag, sawClearDiag, sawHover, sawDef bool
	var serverVersion string
	for _, m := range msgs {
		if string(m.ID) == "1" {
			b, _ := json.Marshal(m.Result)
			var result struct {
				ServerInfo struct {
					Version string `json:"version"`
				} `json:"serverInfo"`
			}
			if err := json.Unmarshal(b, &result); err != nil {
				t.Fatalf("invalid initialize result: %v", err)
			}
			serverVersion = result.ServerInfo.Version
		}
		if m.Method == "textDocument/publishDiagnostics" {
			var p struct {
				Diagnostics []diagnostic `json:"diagnostics"`
			}
			_ = json.Unmarshal(m.Params, &p)
			if len(p.Diagnostics) > 0 {
				sawErrorDiag = true
			} else {
				sawClearDiag = true
			}
		}
		if string(m.ID) == "2" {
			b, _ := json.Marshal(m.Result)
			if strings.Contains(string(b), "math.sqrt") {
				sawHover = true
			}
		}
		if string(m.ID) == "3" {
			b, _ := json.Marshal(m.Result)
			if strings.Contains(string(b), `"line":1`) {
				sawDef = true
			}
		}
	}
	if serverVersion != version.Version {
		t.Fatalf("expected LSP version %q, got %q", version.Version, serverVersion)
	}
	if !sawErrorDiag || !sawClearDiag {
		t.Fatalf("expected error diagnostic then clear diagnostic, got err=%v clear=%v", sawErrorDiag, sawClearDiag)
	}
	if !sawHover {
		t.Fatal("expected hover documentation for math.sqrt")
	}
	if !sawDef {
		t.Fatal("expected go-to-definition for double on line 1")
	}
}

func TestASTSymbolsRespectNestedScopesAndParameters(t *testing.T) {
	text := "create variable named item set to 1.\n" +
		"define outer with item.\n" +
		"  create variable named local set to item.\n" +
		"  check if true.\n" +
		"    create variable named item set to 2.\n" +
		"    show item.\n" +
		"  end check.\n" +
		"  show local.\n" +
		"end define.\n" +
		"show item."
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///symbols.eng"
	server.docs[uri] = text
	server.updateSymbols(uri, text)

	result := invokeSymbolHandler(t, server, uri, "textDocument/documentSymbol", position{})
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var documentSymbols []documentSymbol
	if err := json.Unmarshal(encoded, &documentSymbols); err != nil {
		t.Fatal(err)
	}
	names := make(map[string]int)
	for _, symbol := range documentSymbols {
		names[symbol.Name]++
	}
	for name, count := range map[string]int{"item": 3, "outer": 1, "local": 1} {
		if names[name] != count {
			t.Errorf("document symbol count for %q = %d, want %d", name, names[name], count)
		}
	}

	nestedUse := strings.Index(text, "show item.") + len("show item")
	nestedDefinition := invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(text, nestedUse))
	assertDefinitionLine(t, nestedDefinition, 4)

	parameterUse := strings.Index(text, "set to item") + len("set to item")
	parameterDefinition := invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(text, parameterUse))
	assertDefinitionLine(t, parameterDefinition, 1)

	globalUse := strings.LastIndex(text, "show item.") + len("show item")
	globalDefinition := invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(text, globalUse))
	assertDefinitionLine(t, globalDefinition, 0)
}

func TestInvalidEditKeepsLastValidASTSymbols(t *testing.T) {
	valid := "define greet with name.\n" +
		"  show name.\n" +
		"end define.\n" +
		"show call greet with \"world\"."
	invalid := "define greet with name.\n" +
		"  show name.\n" +
		"end define.\n" +
		"show call greet with ."
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///temporary-error.eng"
	server.docs[uri] = valid
	server.updateSymbols(uri, valid)
	server.docs[uri] = invalid
	server.updateSymbols(uri, invalid)

	use := strings.Index(invalid, "show name.") + len("show name")
	hover := invokeSymbolHandler(t, server, uri, "textDocument/hover", positionAtOffset(invalid, use))
	encoded, err := json.Marshal(hover)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "parameter name") {
		t.Fatalf("hover did not use the last valid parameter symbol: %s", encoded)
	}
	definition := invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(invalid, use))
	assertDefinitionLine(t, definition, 0)

	completions := invokeSymbolHandler(t, server, uri, "textDocument/completion", position{})
	completionBytes, err := json.Marshal(completions)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(completionBytes), `"label":"greet"`) {
		t.Fatalf("completion lost last valid function symbol: %s", completionBytes)
	}
}

func TestCompletionFiltersByCursorPrefix(t *testing.T) {
	text := `show call text.s with "value".`
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///completion-prefix.eng"
	server.docs[uri] = text

	cursor := positionAtOffset(text, strings.Index(text, "text.s")+len("text.s"))
	items := completionItemsAt(t, server, uri, cursor)
	var labels []string
	for _, item := range items {
		labels = append(labels, item.Label)
	}
	if got, want := strings.Join(labels, ","), "text.split,text.starts_with"; got != want {
		t.Fatalf("completion labels = %q, want %q", got, want)
	}
}

func TestCompletionUsesModuleMemberContext(t *testing.T) {
	tests := []struct {
		module string
		member string
	}{
		{module: "math", member: "math.sqrt"},
		{module: "text", member: "text.split"},
		{module: "time", member: "time.now"},
		{module: "sys", member: "sys.args"},
		{module: "json", member: "json.parse"},
		{module: "dom", member: "dom.render"},
	}
	for _, test := range tests {
		t.Run(test.module, func(t *testing.T) {
			text := "show call " + test.module + "."
			server := NewServer(strings.NewReader(""), &bytes.Buffer{})
			uri := "file:///completion-member.eng"
			server.docs[uri] = text

			cursor := positionAtOffset(text, len(text))
			items := completionItemsAt(t, server, uri, cursor)
			if len(items) == 0 {
				t.Fatal("got no module member completions")
			}
			foundMember := false
			for _, item := range items {
				if !strings.HasPrefix(item.Label, test.module+".") {
					t.Errorf("completion %q is outside module %q", item.Label, test.module)
				}
				if item.Label == test.member {
					foundMember = true
				}
			}
			if !foundMember {
				t.Errorf("completion list does not contain %q", test.member)
			}
		})
	}
}

func TestCompletionRanksVisibleSymbolsAndSortsDeterministically(t *testing.T) {
	text := "define render with argument.\n" +
		"  create variable named local set to argument.\n" +
		"  show local.\n" +
		"end define."
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///completion-order.eng"
	server.docs[uri] = text
	server.updateSymbols(uri, text)

	cursor := positionAtOffset(text, strings.Index(text, "show local")+len("show "))
	items := completionItemsAt(t, server, uri, cursor)
	if len(items) < 3 {
		t.Fatalf("got %d completions, want at least 3", len(items))
	}
	if got, want := []string{items[0].Label, items[1].Label, items[2].Label}, []string{"argument", "local", "render"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("highest-ranked completions = %v, want %v", got, want)
	}

	server.docs[uri] = ""
	var first []byte
	for i := 0; i < 10; i++ {
		result, err := json.Marshal(invokeSymbolHandler(t, server, uri, "textDocument/completion", position{}))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = result
		} else if !bytes.Equal(result, first) {
			t.Fatalf("completion output changed on iteration %d", i)
		}
	}
}

func invokeSymbolHandler(t *testing.T, server *Server, uri, method string, pos position) any {
	t.Helper()
	params := mustMarshal(map[string]any{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos,
	})
	if method == "textDocument/documentSymbol" {
		params = mustMarshal(map[string]any{"textDocument": map[string]string{"uri": uri}})
	}
	output := &bytes.Buffer{}
	server.out = output
	msg := &rpcMessage{ID: json.RawMessage("99"), Method: method, Params: params}
	switch method {
	case "textDocument/hover":
		server.handleHover(msg)
	case "textDocument/definition":
		server.handleDefinition(msg)
	case "textDocument/completion":
		server.handleCompletion(msg)
	case "textDocument/documentSymbol":
		server.handleDocumentSymbol(msg)
	}
	responses := readAllResponses(t, output.Bytes())
	if len(responses) != 1 {
		t.Fatalf("got %d handler responses, want 1", len(responses))
	}
	return responses[0].Result
}

func completionItemsAt(t *testing.T, server *Server, uri string, pos position) []completionItem {
	t.Helper()
	result := invokeSymbolHandler(t, server, uri, "textDocument/completion", pos)
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var items []completionItem
	if err := json.Unmarshal(encoded, &items); err != nil {
		t.Fatal(err)
	}
	return items
}

func assertDefinitionLine(t *testing.T, result any, line int) {
	t.Helper()
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var definition location
	if err := json.Unmarshal(encoded, &definition); err != nil {
		t.Fatal(err)
	}
	if definition.Range.Start.Line != line {
		t.Errorf("definition line = %d, want %d", definition.Range.Start.Line, line)
	}
}

func TestImportedDefinitionsResolveAcrossImports(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"plain.eng":            "create variable named shared set to 1.\ndefine plain with value.\ngive back value.\nend define.\n",
		"lib/aliased.eng":      "define value with input.\ngive back input.\nend define.\n",
		"pkg/main.eng":         "use \"nested/inner.eng\".\n",
		"pkg/nested/inner.eng": "define deep with input.\ngive back input.\nend define.\n",
	}
	for relative, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	text := "use \"plain\".\n" +
		"use \"lib/aliased.eng\" as lib.\n" +
		"use \"pkg/main.eng\" as pkg.\n" +
		"show call plain with 1.\n" +
		"show call lib.value with 1.\n" +
		"show call pkg.deep with 1.\n" +
		"show shared.\n"
	uri := fileURI(filepath.Join(dir, "main.eng"))
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	server.docs[uri] = text
	server.updateSymbols(uri, text)

	tests := []struct {
		name       string
		use        string
		module     string
		definition string
		line       int
		character  int
	}{
		{name: "unaliased relative import", use: "plain", module: "plain.eng", definition: "plain", line: 1, character: 7},
		{name: "unaliased variable import", use: "shared", module: "plain.eng", definition: "shared", line: 0, character: strings.Index(files["plain.eng"], "shared")},
		{name: "aliased import", use: "lib.value", module: "lib/aliased.eng", definition: "value", line: 0, character: 7},
		{name: "nested aliased import", use: "pkg.deep", module: "pkg/nested/inner.eng", definition: "deep", line: 0, character: 7},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cursor := positionAtOffset(text, strings.LastIndex(text, test.use)+len(test.use)/2)
			result := invokeSymbolHandler(t, server, uri, "textDocument/definition", cursor)
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var got location
			if err := json.Unmarshal(encoded, &got); err != nil {
				t.Fatal(err)
			}
			wantURI := fileURI(filepath.Join(dir, filepath.FromSlash(test.module)))
			wantRange := lspRange{
				Start: position{Line: test.line, Character: test.character},
				End:   position{Line: test.line, Character: test.character + len(test.definition)},
			}
			if got.URI != wantURI {
				t.Errorf("definition URI = %q, want %q", got.URI, wantURI)
			}
			if got.Range != wantRange {
				t.Errorf("definition range = %#v, want %#v", got.Range, wantRange)
			}
		})
	}
}

func TestImportedDefinitionFailuresReturnNoLocation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.eng"), []byte("use \"b.eng\".\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.eng"), []byte("use \"a.eng\".\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		text string
	}{
		{name: "missing file", text: "use \"missing.eng\".\nshow call target with 1."},
		{name: "invalid path", text: "use \"" + string([]byte{0}) + "\".\nshow call target with 1."},
		{name: "circular imports", text: "use \"a.eng\".\nshow call target with 1."},
		{name: "invalid module syntax", text: "use \"broken.eng\".\nshow call target with 1."},
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.eng"), []byte("define broken.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			uri := fileURI(filepath.Join(dir, "main.eng"))
			server := NewServer(strings.NewReader(""), &bytes.Buffer{})
			server.docs[uri] = test.text
			server.updateSymbols(uri, test.text)
			cursor := positionAtOffset(test.text, strings.Index(test.text, "target")+len("target")/2)
			if result := invokeSymbolHandler(t, server, uri, "textDocument/definition", cursor); result != nil {
				t.Fatalf("definition = %#v, want nil", result)
			}
		})
	}
}

func TestStopHereAndIfElseBlockScopes(t *testing.T) {
	text := `create variable named value set to "outer".
define helper with arg.
    check if arg.
        create variable named value set to "then".
        show value.
    otherwise.
        show value.
    stop here.
    show arg.
stop here.
show value.
`
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///scopes.eng"
	server.docs[uri] = text
	server.updateSymbols(uri, text)

	thenUse := strings.Index(text, "        show value.") + len("        show ")
	elseUse := strings.Index(text, "otherwise.\n        show value.") + len("otherwise.\n        show ")
	argUse := strings.Index(text, "    show arg.") + len("    show ")
	outerUse := strings.LastIndex(text, "show value.") + len("show ")

	assertDefinitionLine(t, invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(text, thenUse)), 3)
	// Inside otherwise., the variable declared in the check if consequent must not shadow outer.
	assertDefinitionLine(t, invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(text, elseUse)), 0)
	// Inside helper after inner stop here., parameter arg must still resolve inside helper.
	assertDefinitionLine(t, invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(text, argUse)), 1)
	// After helper's stop here., value resolves to outer line 0 and arg is out of scope.
	assertDefinitionLine(t, invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(text, outerUse)), 0)
	if got := invokeSymbolHandler(t, server, uri, "textDocument/definition", positionAtOffset(text, len(text))); got != nil {
		t.Fatalf("expected nil definition at EOF, got %#v", got)
	}
}

func TestImportedHoverAndCompletion(t *testing.T) {
	dir := t.TempDir()
	libSrc := "define double with n.\n    give back n times 2.\nend define.\ndefine triple with n.\n    give back n times 3.\nend define.\n"
	sharedSrc := "create variable named factor set to 2.\n"
	if err := os.WriteFile(filepath.Join(dir, "mathlib.eng"), []byte(libSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shared.eng"), []byte(sharedSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	validText := "use \"mathlib.eng\" as m.\nuse \"shared.eng\".\nshow call m.double with factor.\n"
	uri := fileURI(filepath.Join(dir, "main.eng"))
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	server.docs[uri] = validText
	server.updateSymbols(uri, validText)

	hoverPos := positionAtOffset(validText, strings.Index(validText, "m.double")+len("m.dou"))
	hover := invokeSymbolHandler(t, server, uri, "textDocument/hover", hoverPos)
	encoded, err := json.Marshal(hover)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "define double with n") || !strings.Contains(string(encoded), "mathlib.eng:1") {
		t.Fatalf("unexpected imported hover payload: %s", encoded)
	}

	// Simulate typing an incomplete member access while keeping cached imports from last valid parse.
	editingText := validText + "show call m."
	server.docs[uri] = editingText
	server.updateSymbols(uri, editingText)

	items := completionItemsAt(t, server, uri, positionAtOffset(editingText, len(editingText)))
	var labels []string
	for _, item := range items {
		labels = append(labels, item.Label)
	}
	if got, want := strings.Join(labels, ","), "m.double,m.triple"; got != want {
		t.Fatalf("imported alias completions = %q, want %q", got, want)
	}
}

func formattingEdits(t *testing.T, server *Server, uri string) []textEdit {
	t.Helper()
	output := &bytes.Buffer{}
	server.out = output
	msg := &rpcMessage{
		ID:     json.RawMessage("100"),
		Method: "textDocument/formatting",
		Params: mustMarshal(map[string]any{
			"textDocument": map[string]string{"uri": uri},
			"options":      map[string]any{"tabSize": 4, "insertSpaces": true},
		}),
	}
	server.handleFormatting(msg)
	responses := readAllResponses(t, output.Bytes())
	if len(responses) != 1 {
		t.Fatalf("got %d formatting responses, want 1", len(responses))
	}
	encoded, err := json.Marshal(responses[0].Result)
	if err != nil {
		t.Fatal(err)
	}
	var edits []textEdit
	if err := json.Unmarshal(encoded, &edits); err != nil {
		t.Fatalf("formatting result %s is not a TextEdit array: %v", encoded, err)
	}
	if edits == nil {
		t.Fatalf("formatting result = %s, want a JSON array (possibly empty), not null", encoded)
	}
	return edits
}

func TestFormattingReturnsFullDocumentEdit(t *testing.T) {
	text := "define greet with name.\nshow name.\nend define.\nshow call greet with \"world\"."
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///format.eng"
	server.docs[uri] = text

	edits := formattingEdits(t, server, uri)
	if len(edits) != 1 {
		t.Fatalf("got %d edits, want 1 full-document edit: %#v", len(edits), edits)
	}
	wantRange := lspRange{
		Start: position{Line: 0, Character: 0},
		End:   positionAtOffset(text, len(text)),
	}
	if edits[0].Range != wantRange {
		t.Errorf("edit range = %#v, want %#v", edits[0].Range, wantRange)
	}
	wantText := "define greet with name.\n    show name.\nend define.\nshow call greet with \"world\".\n"
	if edits[0].NewText != wantText {
		t.Errorf("formatted text = %q, want %q", edits[0].NewText, wantText)
	}
}

func TestFormattingRangeEndUsesUTF16Columns(t *testing.T) {
	text := "show 1.\r\nshow \"😀\"."
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///format-unicode.eng"
	server.docs[uri] = text

	edits := formattingEdits(t, server, uri)
	if len(edits) != 1 {
		t.Fatalf("got %d edits, want 1: %#v", len(edits), edits)
	}
	// The emoji occupies two UTF-16 code units, so the last line is
	// 10 characters wide in LSP coordinates.
	wantEnd := position{Line: 1, Character: 10}
	if edits[0].Range.End != wantEnd {
		t.Errorf("edit range end = %#v, want %#v", edits[0].Range.End, wantEnd)
	}
}

func TestFormattingAlreadyFormattedReturnsNoEdits(t *testing.T) {
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///formatted.eng"
	server.docs[uri] = "define greet with name.\n    show name.\nend define.\n"

	if edits := formattingEdits(t, server, uri); len(edits) != 0 {
		t.Fatalf("got %d edits for an already-formatted document, want 0: %#v", len(edits), edits)
	}
}

func TestFormattingInvalidSyntaxReturnsNoEdits(t *testing.T) {
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})
	uri := "file:///invalid.eng"
	// Unindented and missing its closing "end check." — formatting must
	// not rewrite a document that does not parse.
	server.docs[uri] = "check if true.\nshow \"still typing\".\n"

	if edits := formattingEdits(t, server, uri); len(edits) != 0 {
		t.Fatalf("got %d edits for invalid syntax, want 0: %#v", len(edits), edits)
	}
}

func TestFormattingUnknownDocumentReturnsNoEdits(t *testing.T) {
	server := NewServer(strings.NewReader(""), &bytes.Buffer{})

	if edits := formattingEdits(t, server, "file:///never-opened.eng"); len(edits) != 0 {
		t.Fatalf("got %d edits for an unknown document, want 0: %#v", len(edits), edits)
	}
}

func TestInitializeAdvertisesDocumentFormatting(t *testing.T) {
	output := &bytes.Buffer{}
	server := NewServer(strings.NewReader(""), output)
	server.handleMessage(&rpcMessage{ID: json.RawMessage("1"), Method: "initialize"})

	responses := readAllResponses(t, output.Bytes())
	if len(responses) != 1 {
		t.Fatalf("got %d initialize responses, want 1", len(responses))
	}
	encoded, err := json.Marshal(responses[0].Result)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Capabilities struct {
			DocumentFormattingProvider bool `json:"documentFormattingProvider"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	if !result.Capabilities.DocumentFormattingProvider {
		t.Fatalf("initialize result %s does not advertise documentFormattingProvider", encoded)
	}
}
