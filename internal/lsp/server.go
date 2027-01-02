package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/sabtain05/engo/internal/format"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/loader"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/stdlib"
	"github.com/sabtain05/engo/internal/token"
	"github.com/sabtain05/engo/internal/version"
)

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type lspRange struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type location struct {
	URI   string   `json:"uri"`
	Range lspRange `json:"range"`
}

type diagnostic struct {
	Range    lspRange `json:"range"`
	Severity int      `json:"severity"`
	Source   string   `json:"source"`
	Message  string   `json:"message"`
}

type completionItem struct {
	Label         string `json:"label"`
	Kind          int    `json:"kind"`
	Detail        string `json:"detail,omitempty"`
	Documentation string `json:"documentation,omitempty"`
}

type textEdit struct {
	Range   lspRange `json:"range"`
	NewText string   `json:"newText"`
}

type documentSymbol struct {
	Name           string   `json:"name"`
	Kind           int      `json:"kind"`
	Range          lspRange `json:"range"`
	SelectionRange lspRange `json:"selectionRange"`
}

type symbolDef struct {
	name          string
	kind          int
	signature     string
	line          int
	col           int
	offset        int
	alwaysVisible bool
}

type Server struct {
	in             *bufio.Reader
	out            io.Writer
	mu             sync.Mutex
	docs           map[string]string
	symbols        map[string]*symbolTable
	imports        map[string]map[string]loader.DefinitionSource
	moduleResolver *loader.Resolver
}

var builtinDocs = map[string]string{
	"length":           "`call length with v.` — Returns length of text (runes), list, or map.",
	"push":             "`call push with list and item.` — Appends item to list and returns new length.",
	"pop":              "`call pop with list.` — Removes and returns the last item of a list.",
	"remove":           "`call remove with list and index.` — Removes and returns item at index.",
	"slice":            "`call slice with seq and start and end.` — Returns sub-list or sub-text `[start, end)`.",
	"contains":         "`call contains with container and item.` — Checks membership in text, list, or map keys.",
	"keys":             "`call keys with map.` — Returns sorted list of map keys.",
	"values":           "`call values with map.` — Returns list of map values in sorted key order.",
	"has_key":          "`call has_key with map and key.` — Returns true if key exists in map.",
	"get":              "`call get with map and key and fallback.` — Returns map value or fallback.",
	"delete":           "`call delete with map and key.` — Deletes key from map and returns true if it existed.",
	"range":            "`call range with start and end.` — Generates integer list `[start, end)`.",
	"type_of":          "`call type_of with v.` — Returns the runtime type name as text.",
	"to_text":          "`call to_text with v.` — Converts any value to text.",
	"to_number":        "`call to_number with v.` — Converts numeric text or boolean to number.",
	"read_file":        "`call read_file with path.` — Reads UTF-8 file contents (subject to IOPolicy).",
	"write_file":       "`call write_file with path and content.` — Writes text to file (subject to IOPolicy).",
	"append_file":      "`call append_file with path and content.` — Appends text to file (subject to IOPolicy).",
	"file_exists":      "`call file_exists with path.` — Returns true if file exists (subject to IOPolicy).",
	"math.abs":         "`call math.abs with x.` — Absolute value of x.",
	"math.floor":       "`call math.floor with x.` — Largest integer <= x.",
	"math.ceil":        "`call math.ceil with x.` — Smallest integer >= x.",
	"math.round":       "`call math.round with x.` — Rounds x to nearest integer.",
	"math.round_to":    "`call math.round_to with x and places.` — Rounds x to N decimal places.",
	"math.format":      "`call math.format with x and places.` — Formats x with fixed decimal places as text.",
	"math.sqrt":        "`call math.sqrt with x.` — Square root of non-negative x.",
	"math.pow":         "`call math.pow with base and exp.` — Raises base to exp.",
	"math.min":         "`call math.min with a and b.` — Returns smaller of a and b.",
	"math.max":         "`call math.max with a and b.` — Returns larger of a and b.",
	"math.pi":          "`call math.pi.` — Returns mathematical constant pi.",
	"text.upper":       "`call text.upper with s.` — Converts text to uppercase.",
	"text.lower":       "`call text.lower with s.` — Converts text to lowercase.",
	"text.trim":        "`call text.trim with s.` — Trims leading and trailing whitespace.",
	"text.split":       "`call text.split with s and sep.` — Splits text into list by separator.",
	"text.join":        "`call text.join with list and sep.` — Joins list elements into text.",
	"text.replace":     "`call text.replace with s and old and new.` — Replaces all occurrences of old with new.",
	"text.starts_with": "`call text.starts_with with s and prefix.` — Returns true if s starts with prefix.",
	"text.ends_with":   "`call text.ends_with with s and suffix.` — Returns true if s ends with suffix.",
	"text.index_of":    "`call text.index_of with s and sub.` — Returns index of sub or -1.",
	"text.repeat":      "`call text.repeat with s and count.` — Repeats text count times (capped).",
	"text.chars":       "`call text.chars with s.` — Splits text into list of Unicode characters.",
	"time.now":         "`call time.now.` — Current Unix timestamp in seconds.",
	"time.now_ms":      "`call time.now_ms.` — Current Unix timestamp in milliseconds.",
	"time.format":      "`call time.format with sec and layout.` — Formats Unix seconds in UTC.",
	"time.sleep":       "`call time.sleep with ms.` — Sleeps 0–60000 ms (interruptible by --timeout).",
	"sys.args":         "`call sys.args.` — Returns list of CLI arguments.",
	"sys.env":          "`call sys.env with key.` — Returns environment variable or nothing (blocked under --no-io).",
	"sys.read_line":    "`call sys.read_line.` — Reads one line from stdin without prompt.",
	"sys.exit":         "`call sys.exit with code.` — Exits process immediately with code 0–255.",
	"json.parse":       "`call json.parse with s.` — Parses JSON text into Engo maps, lists, numbers, booleans, text, or nothing.",
	"json.stringify":   "`call json.stringify with v.` — Serializes an Engo value into compact JSON text.",
	"dom.select":       "`call dom.select with selector.` — Selects first matching DOM element handle or nothing.",
	"dom.select_all":   "`call dom.select_all with selector.` — Returns list of matching DOM element handles.",
	"dom.create":       "`call dom.create with tag.` — Creates a new DOM element and returns its handle.",
	"dom.append":       "`call dom.append with parent and child.` — Appends child element to parent element or selector.",
	"dom.remove":       "`call dom.remove with el.` — Removes a DOM element from its parent.",
	"dom.clear":        "`call dom.clear with el.` — Clears all child nodes and text inside an element.",
	"dom.set_text":     "`call dom.set_text with el and text.` — Sets textContent of an element safely.",
	"dom.get_text":     "`call dom.get_text with el.` — Reads textContent of an element.",
	"dom.set_html":     "`call dom.set_html with el and html.` — Sets innerHTML markup on an element.",
	"dom.get_value":    "`call dom.get_value with el.` — Reads value of a form input or textarea.",
	"dom.set_value":    "`call dom.set_value with el and value.` — Sets value on a form input or textarea.",
	"dom.set_attr":     "`call dom.set_attr with el and name and value.` — Sets an HTML attribute on an element.",
	"dom.get_attr":     "`call dom.get_attr with el and name.` — Gets an HTML attribute value or nothing.",
	"dom.set_style":    "`call dom.set_style with el and prop and value.` — Sets an inline CSS style property.",
	"dom.add_class":    "`call dom.add_class with el and name.` — Adds a CSS class to an element.",
	"dom.remove_class": "`call dom.remove_class with el and name.` — Removes a CSS class from an element.",
	"dom.toggle_class": "`call dom.toggle_class with el and name.` — Toggles a CSS class and returns active state.",
	"dom.on":           "`call dom.on with el and event and handler.` — Binds a DOM event listener to an Engo function.",
	"dom.set_title":    "`call dom.set_title with title.` — Updates document.title in the browser.",
	"dom.render":       "`call dom.render with target and spec.` — Mounts a declarative UI element tree into target.",
}

var keywordDocs = map[string]string{
	"create":    "`create variable named x set to value.` — Declares a variable.",
	"show":      "`show expr.` — Prints a value followed by a newline.",
	"ask":       "`ask \"Prompt: \"` — Prompts and reads one line from stdin.",
	"check":     "`check if cond. ... otherwise. ... end check.` — Conditional branch.",
	"otherwise": "`otherwise.` / `otherwise check if cond.` — Alternative conditional branch.",
	"repeat":    "`repeat while cond.` / `repeat until cond.` — Condition-driven loop.",
	"for":       "`for each item in col. ... end each.` — Iterates over list, text, or sorted map keys.",
	"define":    "`define name with a and b. ... end define.` — Defines a function.",
	"give":      "`give back expr.` — Returns a value from a function.",
	"call":      "`call fn with a and b.` — Invokes a user function or builtin.",
	"try":       "`try. ... on error as err. ... end try.` — Handles runtime errors.",
	"raise":     "`raise expr.` — Throws a runtime error.",
	"use":       "`use \"math\".` / `use \"file.eng\" as alias.` — Imports stdlib or local module.",
	"nothing":   "`nothing` — Explicit empty value.",
}

func NewServer(in io.Reader, out io.Writer) *Server {
	return &Server{
		in:             bufio.NewReader(in),
		out:            out,
		docs:           make(map[string]string),
		symbols:        make(map[string]*symbolTable),
		imports:        make(map[string]map[string]loader.DefinitionSource),
		moduleResolver: loader.NewResolver(stdlib.IOPolicy{}),
	}
}

func (s *Server) Run() error {
	for {
		payload, err := s.readMessage()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		var msg rpcMessage
		if err := json.Unmarshal(payload, &msg); err != nil {
			continue
		}
		if stop := s.handleMessage(&msg); stop {
			return nil
		}
	}
}

func (s *Server) readMessage() ([]byte, error) {
	contentLength := -1
	for {
		line, err := s.in.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			val := strings.TrimSpace(line[len("content-length:"):])
			n, err := strconv.Atoi(val)
			if err == nil {
				contentLength = n
			}
		}
	}
	if contentLength < 0 {
		return nil, io.EOF
	}
	buf := make([]byte, contentLength)
	if _, err := io.ReadFull(s.in, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func (s *Server) writeMessage(msg rpcMessage) {
	msg.JSONRPC = "2.0"
	body, err := json.Marshal(msg)
	if err != nil {
		return
	}
	var frame bytes.Buffer
	fmt.Fprintf(&frame, "Content-Length: %d\r\n\r\n", len(body))
	frame.Write(body)
	s.mu.Lock()
	_, _ = s.out.Write(frame.Bytes())
	s.mu.Unlock()
}

func (s *Server) handleMessage(msg *rpcMessage) bool {
	switch msg.Method {
	case "initialize":
		s.writeMessage(rpcMessage{
			ID: msg.ID,
			Result: map[string]any{
				"capabilities": map[string]any{
					"textDocumentSync": 1,
					"hoverProvider":    true,
					"completionProvider": map[string]any{
						"triggerCharacters": []string{".", " "},
					},
					"definitionProvider":         true,
					"documentSymbolProvider":     true,
					"documentFormattingProvider": true,
				},
				"serverInfo": map[string]string{
					"name":    "engo-lsp",
					"version": version.Version,
				},
			},
		})
	case "shutdown":
		s.writeMessage(rpcMessage{ID: msg.ID, Result: nil})
	case "exit":
		return true
	case "textDocument/didOpen":
		var p struct {
			TextDocument struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			s.docs[p.TextDocument.URI] = p.TextDocument.Text
			s.updateSymbols(p.TextDocument.URI, p.TextDocument.Text)
			s.publishDiagnostics(p.TextDocument.URI, p.TextDocument.Text)
		}
	case "textDocument/didChange":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		if json.Unmarshal(msg.Params, &p) == nil && len(p.ContentChanges) > 0 {
			text := p.ContentChanges[len(p.ContentChanges)-1].Text
			s.docs[p.TextDocument.URI] = text
			s.updateSymbols(p.TextDocument.URI, text)
			s.publishDiagnostics(p.TextDocument.URI, text)
		}
	case "textDocument/didSave":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			if text, ok := s.docs[p.TextDocument.URI]; ok {
				s.publishDiagnostics(p.TextDocument.URI, text)
			}
		}
	case "textDocument/didClose":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			delete(s.docs, p.TextDocument.URI)
			delete(s.symbols, p.TextDocument.URI)
			delete(s.imports, p.TextDocument.URI)
		}
	case "textDocument/hover":
		s.handleHover(msg)
	case "textDocument/completion":
		s.handleCompletion(msg)
	case "textDocument/definition":
		s.handleDefinition(msg)
	case "textDocument/documentSymbol":
		s.handleDocumentSymbol(msg)
	case "textDocument/formatting":
		s.handleFormatting(msg)
	}
	return false
}

func uriToDir(rawURI string) string {
	u, err := url.Parse(rawURI)
	if err != nil || u.Scheme != "file" {
		return "."
	}
	p := u.Path
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.Dir(filepath.FromSlash(p))
}

func (s *Server) publishDiagnostics(uri, text string) {
	diags := make([]diagnostic, 0)
	_, err := pipeline.CompileSourceWithResolver(text, uriToDir(uri), s.moduleResolver)
	if err != nil {
		var synErr *pipeline.SyntaxErrors
		if errors.As(err, &synErr) {
			for i, message := range synErr.Messages {
				span := token.Span{}
				if i < len(synErr.Spans) {
					span = synErr.Spans[i]
				}
				diags = append(diags, diagnosticForSpan(text, span, message))
			}
		} else {
			var positionErr *token.PositionError
			if errors.As(err, &positionErr) {
				diags = append(diags, diagnosticForSpan(text, positionErr.Span, positionErr.Error()))
			} else {
				diags = append(diags, diagnosticForSpan(text, token.Span{}, err.Error()))
			}
		}
	}

	s.writeMessage(rpcMessage{
		Method: "textDocument/publishDiagnostics",
		Params: mustMarshal(map[string]any{
			"uri":         uri,
			"diagnostics": diags,
		}),
	})
}

func diagnosticForSpan(text string, span token.Span, message string) diagnostic {
	return diagnostic{
		Range: lspRange{
			Start: positionAtOffset(text, span.Start),
			End:   positionAtOffset(text, span.End),
		},
		Severity: 1,
		Source:   "engo",
		Message:  message,
	}
}

func positionAtOffset(text string, offset int) position {
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	pos := position{}
	for i := 0; i < offset; {
		r, size := utf8.DecodeRuneInString(text[i:offset])
		if r == '\r' && i+size < len(text) && text[i+size] == '\n' {
			i += size
			continue
		}
		if r == '\n' {
			pos.Line++
			pos.Character = 0
		} else {
			pos.Character += utf16.RuneLen(r)
		}
		i += size
	}
	return pos
}

func (s *Server) handleHover(msg *rpcMessage) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Position position `json:"position"`
	}
	if json.Unmarshal(msg.Params, &p) != nil {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: nil})
		return
	}
	text := s.docs[p.TextDocument.URI]
	word := wordAt(text, p.Position)
	if word == "" {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: nil})
		return
	}
	if doc, ok := builtinDocs[word]; ok {
		s.sendHover(msg.ID, doc)
		return
	}
	if doc, ok := keywordDocs[strings.ToLower(word)]; ok {
		s.sendHover(msg.ID, doc)
		return
	}
	if table := s.symbols[p.TextDocument.URI]; table != nil {
		if sym, ok := table.resolve(word, offsetAtPosition(text, p.Position)); ok {
			s.sendHover(msg.ID, fmt.Sprintf("`%s` (defined on line %d)", sym.signature, sym.line+1))
			return
		}
	}
	if source, ok := s.imports[p.TextDocument.URI][word]; ok {
		pos := positionAtOffset(source.Source, source.Span.Start)
		sig := importedSymbolSignature(source, word)
		s.sendHover(msg.ID, fmt.Sprintf("`%s` (imported from %s:%d)", sig, filepath.Base(source.Path), pos.Line+1))
		return
	}
	s.writeMessage(rpcMessage{ID: msg.ID, Result: nil})
}

func importedSymbolSignature(source loader.DefinitionSource, fallback string) string {
	pos := positionAtOffset(source.Source, source.Span.Start)
	line := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sourceLine(source.Source, pos.Line+1)), "."))
	if line != "" {
		return line
	}
	return fallback
}

func (s *Server) sendHover(id json.RawMessage, md string) {
	s.writeMessage(rpcMessage{
		ID: id,
		Result: map[string]any{
			"contents": map[string]string{
				"kind":  "markdown",
				"value": md,
			},
		},
	})
}

func (s *Server) handleCompletion(msg *rpcMessage) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Position position `json:"position"`
	}
	if json.Unmarshal(msg.Params, &p) != nil {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: []completionItem{}})
		return
	}
	text := s.docs[p.TextDocument.URI]
	offset := offsetAtPosition(text, p.Position)
	prefix := completionPrefixAt(text, p.Position)
	imported := s.imports[p.TextDocument.URI]
	module := completionModuleContext(prefix, imported)
	type rankedItem struct {
		item completionItem
		rank int
	}
	items := make([]rankedItem, 0, len(builtinDocs)+len(keywordDocs)+len(imported)+16)
	appendItem := func(item completionItem, rank int) {
		if !strings.HasPrefix(item.Label, prefix) {
			return
		}
		if module != "" && !strings.HasPrefix(item.Label, module+".") {
			return
		}
		if item.Label == prefix {
			rank = -1
		}
		items = append(items, rankedItem{item: item, rank: rank})
	}
	for name, doc := range builtinDocs {
		appendItem(completionItem{Label: name, Kind: 3, Detail: "builtin", Documentation: doc}, 2)
	}
	for kw, doc := range keywordDocs {
		appendItem(completionItem{Label: kw, Kind: 14, Detail: "keyword", Documentation: doc}, 2)
	}
	symbols := make(map[string]symbolDef)
	table := s.symbols[p.TextDocument.URI]
	for _, sym := range s.documentSymbols(p.TextDocument.URI) {
		selected, exists := symbols[sym.name]
		if !exists {
			symbols[sym.name] = sym
			continue
		}
		if table != nil {
			resolved, ok := table.resolve(sym.name, offset)
			if ok && resolved.offset == sym.offset && resolved.offset != selected.offset {
				symbols[sym.name] = sym
			}
		}
	}
	for _, sym := range symbols {
		kind := 6
		if sym.kind == 12 {
			kind = 3
		}
		rank := 2
		if table != nil {
			if resolved, ok := table.resolve(sym.name, offset); ok && resolved.offset == sym.offset {
				rank = 0
			}
		}
		appendItem(completionItem{Label: sym.name, Kind: kind, Detail: sym.signature}, rank)
	}
	for name, source := range imported {
		if _, shadowed := symbols[name]; shadowed {
			continue
		}
		sig := importedSymbolSignature(source, name)
		kind := 6
		if strings.HasPrefix(strings.ToLower(sig), "define ") {
			kind = 3
		}
		appendItem(completionItem{
			Label:  name,
			Kind:   kind,
			Detail: fmt.Sprintf("%s (%s)", sig, filepath.Base(source.Path)),
		}, 1)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].rank != items[j].rank {
			return items[i].rank < items[j].rank
		}
		if items[i].item.Label != items[j].item.Label {
			return items[i].item.Label < items[j].item.Label
		}
		if items[i].item.Kind != items[j].item.Kind {
			return items[i].item.Kind < items[j].item.Kind
		}
		if items[i].item.Detail != items[j].item.Detail {
			return items[i].item.Detail < items[j].item.Detail
		}
		return items[i].item.Documentation < items[j].item.Documentation
	})
	result := make([]completionItem, 0, len(items))
	for _, item := range items {
		result = append(result, item.item)
	}
	s.writeMessage(rpcMessage{ID: msg.ID, Result: result})
}

func completionPrefixAt(text string, pos position) string {
	offset := offsetAtPosition(text, pos)
	lineStart := strings.LastIndex(text[:offset], "\n") + 1
	start := offset
	for start > lineStart {
		b := text[start-1]
		if !((b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '.') {
			break
		}
		start--
	}
	return text[start:offset]
}

func completionModuleContext(prefix string, imported map[string]loader.DefinitionSource) string {
	dot := strings.LastIndex(prefix, ".")
	if dot < 0 {
		return ""
	}
	mod := prefix[:dot]
	switch mod {
	case "math", "text", "time", "sys", "json", "dom":
		return mod
	}
	wantPrefix := mod + "."
	for name := range imported {
		if strings.HasPrefix(name, wantPrefix) {
			return mod
		}
	}
	return ""
}

func (s *Server) handleDefinition(msg *rpcMessage) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Position position `json:"position"`
	}
	if json.Unmarshal(msg.Params, &p) != nil {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: nil})
		return
	}
	text := s.docs[p.TextDocument.URI]
	word := wordAt(text, p.Position)
	if table := s.symbols[p.TextDocument.URI]; table != nil {
		if sym, ok := table.resolve(word, offsetAtPosition(text, p.Position)); ok {
			s.writeMessage(rpcMessage{
				ID: msg.ID,
				Result: location{
					URI: p.TextDocument.URI,
					Range: lspRange{
						Start: position{Line: sym.line, Character: sym.col},
						End:   position{Line: sym.line, Character: sym.col + len(sym.name)},
					},
				},
			})
			return
		}
	}
	if source, ok := s.imports[p.TextDocument.URI][word]; ok {
		s.writeMessage(rpcMessage{
			ID: msg.ID,
			Result: location{
				URI: fileURI(source.Path),
				Range: lspRange{
					Start: positionAtOffset(source.Source, source.Span.Start),
					End:   positionAtOffset(source.Source, source.Span.End),
				},
			},
		})
		return
	}
	s.writeMessage(rpcMessage{ID: msg.ID, Result: nil})
}

func (s *Server) handleDocumentSymbol(msg *rpcMessage) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	if json.Unmarshal(msg.Params, &p) != nil {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: []documentSymbol{}})
		return
	}
	syms := s.documentSymbols(p.TextDocument.URI)
	out := make([]documentSymbol, 0, len(syms))
	for _, sym := range syms {
		r := lspRange{
			Start: position{Line: sym.line, Character: sym.col},
			End:   position{Line: sym.line, Character: sym.col + len(sym.name)},
		}
		out = append(out, documentSymbol{
			Name:           sym.name,
			Kind:           sym.kind,
			Range:          r,
			SelectionRange: r,
		})
	}
	s.writeMessage(rpcMessage{ID: msg.ID, Result: out})
}

func (s *Server) handleFormatting(msg *rpcMessage) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	if json.Unmarshal(msg.Params, &p) != nil {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: []textEdit{}})
		return
	}
	text, ok := s.docs[p.TextDocument.URI]
	if !ok {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: []textEdit{}})
		return
	}
	// Never rewrite a document that does not parse: the formatter is
	// line-based, so formatting invalid syntax could move code the user
	// is still typing. Diagnostics already explain the error; returning
	// no edits leaves the document untouched.
	parsed := parser.New(lexer.New(text))
	parsed.ParseProgram()
	if len(parsed.Errors) != 0 {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: []textEdit{}})
		return
	}
	formatted := format.Source(text)
	if formatted == text {
		s.writeMessage(rpcMessage{ID: msg.ID, Result: []textEdit{}})
		return
	}
	s.writeMessage(rpcMessage{
		ID: msg.ID,
		Result: []textEdit{{
			Range: lspRange{
				Start: position{Line: 0, Character: 0},
				End:   positionAtOffset(text, len(text)),
			},
			NewText: formatted,
		}},
	})
}

func wordAt(text string, pos position) string {
	lines := strings.Split(text, "\n")
	if pos.Line < 0 || pos.Line >= len(lines) {
		return ""
	}
	line := lines[pos.Line]
	if pos.Character < 0 || pos.Character > len(line) {
		return ""
	}
	isIdent := func(b byte) bool {
		return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '.'
	}
	start := pos.Character
	for start > 0 && isIdent(line[start-1]) {
		start--
	}
	end := pos.Character
	for end < len(line) && isIdent(line[end]) {
		end++
	}
	return strings.Trim(line[start:end], ".")
}

func (s *Server) updateSymbols(uri, text string) {
	table, valid := parseSymbolTable(text)
	if valid {
		s.symbols[uri] = table
		p := parser.New(lexer.New(text))
		program := p.ParseProgram()
		if len(p.Errors) != 0 {
			return
		}
		_, definitions, err := s.moduleResolver.ResolveWithMetadata(program, uriToDir(uri))
		if err != nil {
			delete(s.imports, uri)
			return
		}
		s.imports[uri] = definitions
	}
}

func fileURI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	slashed := filepath.ToSlash(abs)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return (&url.URL{Scheme: "file", Path: slashed}).String()
}

func (s *Server) documentSymbols(uri string) []symbolDef {
	if table := s.symbols[uri]; table != nil {
		return table.symbols
	}
	return nil
}

func offsetAtPosition(text string, pos position) int {
	if pos.Line < 0 || pos.Character < 0 {
		return 0
	}
	offset := 0
	line := 0
	for offset < len(text) && line < pos.Line {
		if text[offset] == '\n' {
			line++
		}
		offset++
	}
	if line != pos.Line {
		return len(text)
	}
	characters := 0
	for offset < len(text) && text[offset] != '\n' {
		r, size := utf8.DecodeRuneInString(text[offset:])
		next := characters + utf16.RuneLen(r)
		if next > pos.Character {
			break
		}
		characters = next
		offset += size
	}
	return offset
}

func mustMarshal(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
