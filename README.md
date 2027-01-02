<div align="center">

# Engo

**A natural-English programming language and sandboxed rules engine built in Go.**  
Compiled to bytecode, executed on a fast stack-based VM, and embeddable in Go & WebAssembly.

[![Latest Release](https://img.shields.io/github/v/release/sabtain05/engo?style=flat-square&color=blue)](https://github.com/sabtain05/engo/releases)
[![Go Version](https://img.shields.io/github/go-mod/go-version/sabtain05/engo?style=flat-square)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/sabtain05/engo/pkg/engo.svg)](https://pkg.go.dev/github.com/sabtain05/engo/pkg/engo)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg?style=flat-square)](LICENSE)

[Try the WASM Playground](https://www.sabtainali.me/engo-tutorial) · [Documentation](https://www.sabtainali.me/engo) · [Language Spec](docs/LANGUAGE.md) · [VS Code Extension](https://marketplace.visualstudio.com/items?itemName=sa-developers.engo-language)

</div>

```engo
define greet with name.
    give back "Hello, " plus name plus "!".
end define.

create variable named people set to ["Ada", "Grace", "Linus"].
for each person in people.
    show call greet with person.
end each.
```

## Why Engo?

* **Readable by engineers & domain teams alike:** Express pricing rules, feature flags, and validation pipelines in plain English without sacrificing structured control flow, functions, or modules.
* **Safe to embed in Go (`pkg/engo`):** Compile once and run untrusted scripts in ~`0.37 ms/op` with uncatchable step, timeout, memory, output, and filesystem jail (`VirtualFS` / `--allow-dir`) limits.
* **True bytecode VM + WebAssembly:** Compiles to compact bytecode on a stack VM — and compiles straight to `engo.wasm` with zero duplicate interpreter.
* **Batteries-included toolchain:** Ships with a REPL, formatter (`engo fmt`), test runner (`engo test`), standalone binary bundler (`engo build`), full LSP server (`engo lsp`), Tree-sitter grammar, and VS Code extension.

## Install & Build

Install the latest CLI binary in one command (Go 1.24+):

```bash
go install github.com/sabtain05/engo/cmd/engo@latest
```

Or build from source:

```bash
git clone https://github.com/sabtain05/engo.git
cd engo
go build -o engo ./cmd/engo
```

On Windows:

```powershell
go build -o engo.exe ./cmd/engo
```

Prebuilt binaries for Windows, Linux, and macOS are attached to each [GitHub Release](https://github.com/sabtain05/engo/releases).

## Embedding in Go (`pkg/engo`)

Install the public Go package to run untrusted Engo scripts and business rules safely inside any Go application:

```bash
go get github.com/sabtain05/engo/pkg/engo@latest
```

```go
res, err := engo.RunSandboxed(`
    create variable named total set to 6 times 7.
    show total.
`)
```

For repeated executions (such as per-request rule evaluation), compile once and bind Go structs, JSON inputs, and host Go callbacks on each run:

```go
opts := engo.DefaultSandboxOptions().
    WithGlobal("order", order).
    WithFunc("lookup_coupon", func(args ...any) (any, error) {
        return coupons[args[0].(string)], nil
    })
prog, err := engo.Compile(ruleSource, opts)
res, err := prog.Run(opts.WithGlobal("order", nextOrder))
var quote Quote
err = res.Decode("quote", &quote)
```

See runnable production examples in [`examples/embedding/`](examples/embedding/):
* `examples/embedding/pricing_rules` — dynamic pricing & coupon rules with host callbacks and typed struct decoding
* `examples/embedding/feature_flags` — JSON user context targeting with `WithJSON`
* `examples/embedding/validation_pipeline` — structured invoice validation rules

`DefaultSandboxOptions()` enforces step, timeout, collection, text, I/O, and output capture limits (default `MaxOutputBytes`: 1 MiB) while supporting incremental streaming to a custom `Stdout` writer, optional in-memory `VirtualFS` / `Env` isolation, programmatic `engo.Version()`, and mounted DOM / SSR sessions via `engo.Mount` + `WithMemoryDOM()`.

## WebAssembly Runtime & Browser DOM UI (`cmd/engo-wasm`)

Compile the real Go VM to WebAssembly for browsers and Node.js (zero duplicate interpreter) and build interactive browser UIs with `use "dom".`, `dom.render`, `dom.on`, and `EngoWasm.mount` (see [`examples/browser_dom/`](examples/browser_dom/)):

```bash
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o engo.wasm ./cmd/engo-wasm
```

## CLI Commands

| Command | Description |
| --- | --- |
| `engo repl` | Start the interactive REPL (`help`, `reset`, `quit`/`exit`) |
| `engo run [flags] [file.eng] [args]` | Run an Engo program (default: `main.eng`) with optional forwarded CLI args |
| `engo fmt [-w|-c] <file.eng>` | Format source code (`-w` writes in place, `-c` checks only; preserves multiline string literals) |
| `engo check [file.eng ...]` | Verify syntax, imports, and compilation across one or more files without running |
| `engo test [path] [-run pattern]` | Discover `*_test.eng` files and run matching `test_*` functions |
| `engo build [file.eng] [-o out]` | Bundle bytecode and VM into a standalone executable |
| `engo lsp` | Start the Language Server Protocol (JSON-RPC 2.0) server |
| `engo version` | Print the Engo version (`--version`, `-v`) |

## Sandbox & Security Flags

Run untrusted scripts safely with uncatchable VM limits, file I/O restrictions, and imported-module file paths in runtime stack traces:

```bash
engo run --max-steps 100000 --timeout 2s --max-collection 10000 --max-text 65536 --max-output 1048576 --no-io script.eng
engo run --allow-dir ./data --max-file-size 1048576 script.eng
```

* `--max-steps N`: Stop execution after `N` VM instructions.
* `--timeout DURATION`: Stop execution after the specified duration (e.g. `500ms`, `2s`); interrupts `time.sleep`.
* `--max-collection N`: Cap list and map lengths to `N` entries.
* `--max-text N`: Cap text length in bytes across concatenation and text builtins (default: 10 MiB).
* `--max-output BYTES`: Cap total stdout/prompt output written by the VM.
* `--no-io`: Disable file I/O builtins, file `use` imports (stdlib modules remain allowed), and `sys.env`.
* `--allow-dir DIR`: Jail all file I/O and file imports inside `DIR` (blocks `..`, symlinks, dangling symlinks, UNC paths, and Windows reserved device names).
* `--max-file-size BYTES`: Cap file read, write, and append size (default: 10 MiB).

## Examples

Real-world `.eng` programs and test suites under `examples/` can be run with `engo test`:

```bash
engo test ./examples/rules_engine
engo test ./examples/csv_analyzer
engo test ./examples/algorithms
engo test ./examples -run '^test_binary_search$'
```

## Benchmarks

Measured with `go test -bench=. -benchmem ./benchmarks` on Windows (`amd64`, Intel Core i5-6300U @ 2.40GHz):

| Benchmark | Time / op | Memory / op | Allocs / op |
| --- | --- | --- | --- |
| `BenchmarkRuleEngineSandboxed` | 0.37 ms | 1.08 MiB | 9 |
| `BenchmarkCompileAndRunColdStart` | 0.52 ms | 1.09 MiB | 191 |
| `BenchmarkLoopSum10K` | 3.50 ms | 1.24 MiB | 20,006 |
| `BenchmarkFib25` | 94.04 ms | 14.98 MiB | 606,967 |

## Documentation & Editor Support

* **Language Specification**: [`docs/LANGUAGE.md`](docs/LANGUAGE.md)
* **Docs Site**: [sabtainali.me/engo](https://www.sabtainali.me/engo)
* **Interactive WASM Tutorial & Playground**: [sabtainali.me/engo-tutorial](https://www.sabtainali.me/engo-tutorial) (powered by `cmd/engo-wasm`)
* **Language Server (`engo lsp`)**: Structured UTF-16 diagnostic spans, AST-backed block-scoped symbols with last-valid caching, contextual completion filtering and ranking (including `math`/`text`/`time`/`sys`/`json`/`dom` and imported module members), cross-module go-to-definition and hover docs across relative/nested/aliased imports, hover docs for all 71 builtins, document outline symbols, and native `textDocument/formatting` (full-document edits from the built-in formatter, so any LSP editor can format `.eng` files without spawning `engo fmt`).
* **Tree-sitter Grammar**: [`tree-sitter-engo/`](tree-sitter-engo/) (grammar and highlight queries for Zed, Neovim, Helix, and future GitHub Linguist support).
* **VS Code Extension (`v1.3.0`)**: [Engo Programming Language Support](https://marketplace.visualstudio.com/items?itemName=sa-developers.engo-language) (`sa-developers.engo-language`, source in [`editors/vscode/`](editors/vscode/)) — zero-dependency LSP client wired into `engo lsp`, `engo fmt` document formatting, Run/Test/Check commands, block folding, and a 1-click SHA-256 verified CLI auto-installer.
* **Contributing**: See [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`good first issue`](https://github.com/sabtain05/engo/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) to get started.

## License

MIT

---

<div align="center">
<strong>A Sabtain Ali Production</strong>
</div>
