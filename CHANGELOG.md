# Changelog

All notable changes to Engo are documented in this file.

## [1.2.0] - 2026-12-23

### Added
- Public Go embedding API (`pkg/engo`) with `Compile`, `Program.Run`, `Run`, `RunSandboxed`, `RunFile`, `Check`, `ExitCode`, and `DefaultSandboxOptions()` for safely running untrusted Engo scripts inside Go applications.
- Built-in JSON-RPC 2.0 Language Server (`engo lsp`, `internal/lsp`) supporting real-time compiler diagnostics, hover documentation for all 49 builtins and user-defined symbols, autocomplete, go-to-definition, and document outline symbols.
- Tree-sitter grammar and syntax highlight queries (`tree-sitter-engo/grammar.js`, `tree-sitter-engo/queries/highlights.scm`) for editor integrations and future GitHub Linguist support.
- Real-world dogfooding `.eng` test suites (`examples/rules_engine`, `examples/csv_analyzer`, and `examples/algorithms`) verified with `engo test`.
- Reproducible Go benchmark suite (`benchmarks/bench_test.go`) measuring sandboxed rule-engine execution, cold-start compile+run latency, tight loops, and recursive compute with `b.Loop()`.

### Changed
- Migrated Go module path in `go.mod` and internal imports from `engo` to `github.com/sabtain05/engo` to support `go get github.com/sabtain05/engo/pkg/engo`.
- Bumped CLI, LSP server, and Tree-sitter package versions to `1.2.0`.

## [1.1.0] - 2026-12-18

### Security
- Enforced a shared maximum text length (default 10 MiB, configurable via `--max-text`) across string concatenation (`plus`) and all text-producing builtins so exponential text doubling cannot exhaust memory; violations are uncatchable by `try ... on error`.
- Routed `use` module imports through `IOPolicy` so `--no-io` blocks file imports (while still permitting stdlib modules) and `--allow-dir` jails module loading without leaking file contents in syntax errors.
- Fixed dangling symlink resolution in `IOPolicy` so symlinks pointing to non-existent paths outside `--allow-dir` cannot escape the directory jail; also blocked Windows UNC paths and reserved device names (`CON`, `NUL`, `PRN`, `AUX`, `COM1`–`COM9`, `LPT1`–`LPT9`) under `--allow-dir`.
- Made `time.sleep` deadline-aware so `--timeout` interrupts sleeping scripts immediately at the deadline.
- Bounded all binary bundle decoder allocations in `internal/bundle` against remaining payload bytes so corrupt bundles return clean errors instead of OOM panics.

### Added
- `sys` standard library module: `sys.args()`, `sys.env(key)` (blocked under `--no-io`), `sys.read_line()`, and `sys.exit(code)`.
- CLI argument forwarding on `engo run script.eng [args...]` and standalone bundled executables.
- `--max-text N` flag on `engo run`.
- Regression tests covering all security audit findings and `buildCmd`.

### Fixed
- Spec erratum in `docs/LANGUAGE.md`: removed undocumented `name(1, 2)` call form.

## [1.0.0] - 2026-12-15

### Added
- File I/O security policy (`internal/stdlib/io_policy.go`) with symlink-aware directory jailing, null-byte and directory-read rejection, and configurable maximum file size (default 10 MiB).
- Uncatchable VM security policy enforcement so sandbox violations cannot be intercepted by `try ... on error`.
- CLI security flags on `engo run`: `--no-io`, `--allow-dir DIR`, and `--max-file-size BYTES`.
- Frozen Engo 1.0 Language Specification (`docs/LANGUAGE.md`) and static documentation site (`docs/index.html`).
- MIT License (`LICENSE`) and 1.0 project documentation (`README.md`).

### Changed
- Bumped CLI version to `1.0.0`.
- Routed default `read_file`, `write_file`, `append_file`, and `file_exists` calls through `IOPolicy`.

## [0.6.0] - 2026-12-04

### Added
- Source formatter (`engo fmt [-w|-c]`).
- Syntax and import checker (`engo check`).
- Built-in test runner (`engo test`) discovering `*_test.eng` suites and zero-argument `test_*` functions.
- Self-extracting standalone executable bundler (`engo build [file] [-o out]`).
- GitHub Actions CI matrix (Linux, macOS, Windows) and tag-triggered release workflow.
- Companion VS Code extension (`engo-language` v1.1.0) with TextMate syntax highlighting and bracket/auto-closing rules.

## [0.5.0] - 2026-12-04

### Added
- Structured error handling (`try. ... on error [as err]. ... end try.`) and `raise <expr>.`.
- 32-bit bytecode operands, dynamic VM globals growth, and compiler constant deduplication.
- Uncatchable VM sandbox limits (`--max-steps`, `--timeout`, `--max-collection`).
- Native Go fuzz tests for lexer and parser, plus VM pipeline benchmarks.

## [0.4.0] - 2026-11-20

### Added
- Lists (`[...]`), maps (`{...}`), indexing, and chained index assignment.
- `for each item in collection. ... end each.` loops and `ask <prompt>` input expressions.
- Standard library core builtins, file I/O, and `math`, `text`, and `time` modules.
- Module loader (`use "path" [as alias].`) with cycle detection and deduplication.

## [0.3.0] - 2026-11-15

### Added
- User-defined functions (`define name with a and b. ... end define.`), `give back`, and `call`.
- Function call frames, local scopes, and runtime stack traces.

## [0.2.0] - 2026-11-10

### Added
- Control flow (`check if`, `otherwise check if`, `otherwise`, `repeat while`, `repeat until`).
- Full expression grammar, booleans, decimals, strings, and contextual noise words.

## [0.1.0] - 2026-11-05

### Added
- Initial lexer, parser, compiler, bytecode VM, tree-walker oracle, and interactive REPL.
