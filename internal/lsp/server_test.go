package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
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
