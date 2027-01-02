# Changelog

All notable changes to Engo are documented in this file.

## [Unreleased]

### Added
- **Browser DOM & Interactive UI Framework (`use "dom".`)**: Added 20 DOM built-ins (`dom.select`, `dom.select_all`, `dom.create`, `dom.append`, `dom.remove`, `dom.clear`, `dom.set_text`, `dom.get_text`, `dom.set_html`, `dom.get_value`, `dom.set_value`, `dom.set_attr`, `dom.get_attr`, `dom.set_style`, `dom.add_class`, `dom.remove_class`, `dom.toggle_class`, `dom.on`, `dom.set_title`, `dom.render`), VM `CallFunction` callback execution, `engo.Mount` + `MemoryDOM` SSR engine, real WASM browser DOM bridge (`EngoWasm.mount`), LSP hover/completion for all 71 built-ins, and `examples/browser_dom/`.

### Changed
- Upgraded `docs/index.html` with a mobile three-bar hamburger navigation menu, automatic current-year footer script, removal of the green hero pill, and promotion of Browser DOM & UI Apps into Great Fit Today.

## [1.5.0] - 2027-01-02

### Added
- **Built-in `json` standard library module**: Added `use "json".` with `json.parse(s)` and `json.stringify(v)` (preserving 64-bit integers, enforcing max nesting depth, rejecting trailing data, and wired into `engo lsp` completions and hover docs).
- **Contributor guide & 1-line install**: Added `CONTRIBUTING.md` and `go install github.com/sabtain05/engo/cmd/engo@latest` quickstart instructions.
- **Native LSP document formatting (`textDocument/formatting`)**: Advertised `documentFormattingProvider` in `engo lsp` with full-document UTF-16/CRLF edits and invalid-syntax protection (#25 by @bashmohandes-ahmed).

### Changed
- Bumped CLI, LSP server, `pkg/engo`, language spec, and Tree-sitter versions to `1.5.0` and upgraded `docs/index.html` with hero quick-actions, `EngoWasm` JS API reference, JSON example, copy buttons, and community links.

## [1.4.0] - 2027-01-01

### Added
- **Embeddable Go Rules Engine (`pkg/engo`)**: Added `WithGlobal`, `WithGlobals`, `WithJSON`, `WithFunc`, `WithFuncs`, `WithVirtualFS`, `WithEnv`, `Result.Globals`, `Result.Value`, `Result.JSON`, and `Result.Decode`, backed by a dedicated `OpCallHost` VM opcode, plus three runnable embedding examples under `examples/embedding/` (`pricing_rules`, `feature_flags`, `validation_pipeline`) (#18).
- **WebAssembly Runtime (`cmd/engo-wasm`)**: Added a `GOOS=js GOARCH=wasm` runtime exposing the real Go bytecode VM and formatter to browsers and Node.js with 100% parity (#18).
- **VS Code Extension `v1.3.0` (`editors/vscode/`)**: Added zero-dependency JSON-RPC 2.0 LSP client wired into `engo lsp`, `engo fmt` document formatting, Run/Test/Check commands, block folding, E2E test suite, and 1-click SHA-256 verified CLI auto-installer (#19).
- **CLI & REPL upgrades**: Added `--max-output` CLI flag and strict flag validation (#16), REPL `help`/`reset` commands and stdin wiring (#15), and multi-file `engo check`.
- **LSP & Optimizer upgrades**: Added block-scoped LSP symbols and imported hover/completion (#14), optimizer span preservation and constant folding (#13), and evaluator parity fixes (#17).
- **Programmatic runtime version**: Exported `engo.Version()` in `pkg/engo` so Go hosts can inspect the active Engo runtime version.

### Changed
- Bumped CLI, LSP server, language specification, and Tree-sitter package versions to `1.4.0` and synchronized `README.md`, `docs/LANGUAGE.md`, and `docs/index.html` (#20, #21).

### Fixed
- Aligned Operators and Equality tables in `docs/LANGUAGE.md` and `docs/index.html` with the actual lexer (`+`, `-`, `*`, `/` symbols; word-form `modulo` and comparisons) (#20).

## [1.3.0] - 2026-12-26

### Added
- **Test name filtering (`engo test -run <pattern>`)**: Filter discovered `test_*` functions with regular expressions across single files and nested directories, with invalid regex validation (#5).
- **Imported file paths in runtime stack traces**: Carry imported module source paths through tokens, compiler sparse source maps, VM call frames, and optional trailing standalone bundle metadata (retaining backward compatibility with legacy bundles) (#6).
- **AST-backed LSP symbols with last-valid caching**: Replaced regex symbol extraction in `engo lsp` with AST-derived, scope-aware declarations (parameters, nested blocks, shadowing) and retained the last valid symbol table across temporary syntax errors while editing (#8).
- **Contextual LSP completion filtering and ranking**: Filter completion candidates by typed prefix and cursor context, scope dotted member completions to matching standard-library modules (`math`, `text`, `time`, `sys`), rank visible local/file symbols ahead of general suggestions, and sort deterministically (#9).
- **Cross-module LSP go-to-definition**: Resolve imported function and variable definitions to their exact file URIs and identifier ranges across relative, nested, aliased, and unaliased `use` imports, sharing a cached module resolver with diagnostics (#10).

### Security
- **Sandbox output capture cap (`MaxOutputBytes`)**: Added a 1 MiB default `MaxOutputBytes` budget to `engo.DefaultSandboxOptions()` enforced by the VM across printed output and prompts as an uncatchable runtime error, while preserving incremental writes to custom `Stdout` writers (#3).

### Changed
- **Centralized version reporting**: Moved version metadata into `internal/version` shared by both `engo version` and `engo lsp`, with release-tag injection via `-ldflags` in `.github/workflows/release.yml` (#2).
- Bumped CLI, LSP server, and Tree-sitter package versions to `1.3.0` and updated `README.md`, `docs/LANGUAGE.md`, and `docs/index.html`.

### Fixed
- **Structured LSP diagnostic spans**: Propagated exact lexer byte spans through parser, loader, compiler, and pipeline errors into LSP UTF-16 line/character ranges without parsing error strings, covering EOF, multi-error diagnostics, compiler spans, and non-ASCII text (#7).
- **Multiline string formatting**: Preserved exact whitespace and newline bytes inside multiline string literals during `engo fmt` and accepted CRLF line endings outside strings in `engo fmt -c` (#4).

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
