# Contributing to Engo

Thank you for your interest in contributing to **Engo**! Bug fixes, stdlib additions, LSP enhancements, documentation improvements, and examples are all welcome.

## Getting Started

Requires **Go 1.24+** (zero external Go dependencies):

```bash
git clone https://github.com/sabtain05/engo.git
cd engo
go test -race ./...
go build -o engo ./cmd/engo
```

## Repository Layout

- `cmd/engo/` — CLI entrypoint (`run`, `repl`, `fmt`, `check`, `test`, `build`, `lsp`)
- `cmd/engo-wasm/` — WebAssembly build target for browsers and Node.js
- `pkg/engo/` — Public embeddable Go rules engine API
- `internal/` — Lexer, parser, compiler, optimizer, bytecode VM, stdlib, and LSP server
- `editors/vscode/` — Official zero-dependency VS Code extension
- `docs/` — Language specification (`LANGUAGE.md`) and static documentation site
- `examples/` — Standalone `.eng` programs and Go embedding examples

## Before Opening a Pull Request

1. Run `gofmt -w .` and verify `go vet ./...` passes cleanly.
2. Run `go test -race ./...` and add unit tests covering your change.
3. If you touch runtime/stdlib behavior, also verify the WebAssembly build: `GOOS=js GOARCH=wasm go build ./cmd/engo-wasm`.
4. Keep `docs/LANGUAGE.md`, `docs/index.html`, and `README.md` in sync for user-facing changes.

## Finding Something to Work On

Check open issues labeled `good first issue` on [GitHub Issues](https://github.com/sabtain05/engo/issues), or open a new issue to discuss larger language proposals before writing code.
