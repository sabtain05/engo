```markdown
# Engo

Engo is a dynamically typed, natural-English programming language written in Go, compiled to bytecode and executed on a fast stack-based VM.

```engo
define greet with name.
    give back "Hello, " plus name plus "!".
end define.

create variable named people set to ["Ada", "Grace", "Linus"].
for each person in people.
    show call greet with person.
end each.

```

## Install & Build

Requires Go 1.24+ (built and tested with Go 1.27):

```bash
git clone [https://github.com/sabtain05/engo.git](https://github.com/sabtain05/engo.git)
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
go get [github.com/sabtain05/engo/pkg/engo](https://github.com/sabtain05/engo/pkg/engo)

```

```go
res, err := engo.RunSandboxed(`
    create variable named total set to 6 times 7.
    show total.
`)

```

For repeated executions (such as per-request rule evaluation), compile once and run many times:

```go
opts := engo.DefaultSandboxOptions()
prog, err := engo.Compile(source, opts)
res, err := prog.Run(opts)

```

## CLI Commands

| Command | Description |
| --- | --- |
| `engo repl` | Start the interactive REPL |
| `engo run [flags] [file.eng] [args]` | Run an Engo program (default: `main.eng`) with optional forwarded CLI args |
| `engo fmt [-w|-c] <file.eng>` | Format source code (`-w` writes in place, `-c` checks only) |
| `engo check [file.eng]` | Verify syntax, imports, and compilation without running |
| `engo test [path]` | Discover `*_test.eng` files and run `test_*` functions |
| `engo build [file.eng] [-o out]` | Bundle bytecode and VM into a standalone executable |
| `engo lsp` | Start the Language Server Protocol (JSON-RPC 2.0) server |
| `engo version` | Print the Engo version |

## Sandbox & Security Flags

Run untrusted scripts safely with uncatchable VM limits and file I/O restrictions:

The Go API's `DefaultSandboxOptions()` also caps captured output at 1 MiB; set `MaxOutputBytes` to adjust that limit.

```bash
engo run --max-steps 100000 --timeout 2s --max-collection 10000 --max-text 65536 --no-io script.eng
engo run --allow-dir ./data --max-file-size 1048576 script.eng

```

* `--max-steps N`: Stop execution after `N` VM instructions.
* `--timeout DURATION`: Stop execution after the specified duration (e.g. `500ms`, `2s`); interrupts `time.sleep`.
* `--max-collection N`: Cap list and map lengths to `N` entries.
* `--max-text N`: Cap text length in bytes across concatenation and text builtins (default: 10 MiB).
* `--no-io`: Disable file I/O builtins, file `use` imports (stdlib modules remain allowed), and `sys.env`.
* `--allow-dir DIR`: Jail all file I/O and file imports inside `DIR` (blocks `..`, symlinks, dangling symlinks, UNC paths, and Windows reserved device names).
* `--max-file-size BYTES`: Cap file read, write, and append size (default: 10 MiB).

## Examples

Real-world `.eng` programs and test suites under `examples/` can be run with `engo test`:

```bash
engo test ./examples/rules_engine
engo test ./examples/csv_analyzer
engo test ./examples/algorithms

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

* **Language Specification**: [`docs/LANGUAGE.md`](https://www.google.com/search?q=docs/LANGUAGE.md)
* **Docs Site**: [`[invalid URL]`](https://www.sabtainali.me/engo)
* **Language Server (`engo lsp`)**: Real-time diagnostics, hover docs for all 49 builtins and user-defined symbols, autocomplete, go-to-definition, and document symbols.
* **Tree-sitter Grammar**: [`tree-sitter-engo/`](https://www.google.com/search?q=tree-sitter-engo/) (grammar and highlight queries for Zed, Neovim, Helix, and future GitHub Linguist support).
* **VS Code Extension**: Search for **Engo Programming Language Support** (`sa-developers.engo-language`) on the Visual Studio Marketplace.

## License

MIT

---

<div align="center">
<strong>A Sabtain Ali Production</strong>
</div>
