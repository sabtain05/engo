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