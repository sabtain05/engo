# Changelog

## 1.3.0
- Integrated zero-dependency JSON-RPC 2.0 Language Server client wired directly to `engo lsp`:
  - Live structured UTF-16 diagnostics
  - Contextual completion with deterministic ranking and dotted module support (`math.`, `text.`, `time.`, `sys.`, and aliased `use` imports)
  - Hover documentation for built-ins, keywords, local symbols, and imported symbols
  - Local and cross-module Go-to-Definition
  - AST-backed Document Symbols (Outline view & `Ctrl+Shift+O`)
- Added automatic `engo` CLI discovery (`engo.executablePath` → `PATH` → extension storage) and 1-click SHA-256 verified GitHub Release installer.
- Added Document Formatting via `engo fmt`.
- Added VS Code commands & editor title play button (`Engo: Run Current File`, `Engo: Run Tests`, `Engo: Check Current File`, `Engo: Restart Language Server`, `Engo: Download / Update Engo CLI`).
- Added block folding and smart indentation rules in `language-configuration.json`.

## 1.1.0
- Initial syntax highlighting, file icon, and basic bracket/comment configuration for `.eng` files.
