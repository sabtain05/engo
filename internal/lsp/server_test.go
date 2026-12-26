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
