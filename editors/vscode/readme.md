# Engo Programming Language Support

Official Visual Studio Code extension for **Engo** (`v1.3.0+`), a dynamically typed natural-English programming language written in Go.

## Features

- **Real Language Server (`engo lsp`)**:
  - **Live Diagnostics** with exact UTF-16 line/character spans from the Engo lexer, parser, module loader, and compiler.
  - **Context-Aware Completions** with deterministic ranking for local variables, parameters, user functions, imported module symbols, and dotted stdlib modules (`math.`, `text.`, `time.`, `sys.`).
  - **Hover Documentation** for all 49 built-ins, keywords, local definitions, and imported functions/variables.
  - **Cross-Module Go-to-Definition** (`F12` / `Ctrl+Click`) across local and `use`-imported `.eng` files (relative, nested, and aliased).
  - **Document Outline & Symbols** (`Ctrl+Shift+O`) powered by AST-backed scope-aware symbol tables.
- **Zero-Setup Auto-Installer**:
  - Automatically detects `engo` on your `PATH`, or lets you download the latest SHA-256 verified prebuilt binary from GitHub Releases with one click (Linux, macOS, Windows, amd64/arm64).
- **Formatting & CLI Commands**:
  - Format `.eng` files with `engo fmt` (`Shift+Alt+F` or Format on Save).
  - **Run Current File** (`▶` button in editor title bar), **Run Tests** (`engo test`), **Check File** (`engo check`), and **Restart Language Server**.
- **Syntax Highlighting & Editor Ergonomics**:
  - TextMate grammar for `.eng` files, block folding, smart indentation, bracket matching, and `#` line comments.

## Example

```engo
define greet with name.
    give back "Hello, " plus name plus "!".
end define.

create variable named team set to ["Ada", "Grace", "Linus"].
for each person in team.
    show call greet with person.
end each.
```

## Settings

| Setting | Default | Description |
| --- | --- | --- |
| `engo.executablePath` | `""` | Optional explicit path to the `engo` binary (auto-detected if empty) |
| `engo.lsp.enable` | `true` | Enable/disable the `engo lsp` Language Server |
| `engo.autoPromptInstall` | `true` | Offer 1-click GitHub Release download if `engo` is not on `PATH` |

## Links

- **GitHub & CLI Releases:** https://github.com/sabtain05/engo/releases
- **Interactive Tutorial & WebAssembly Playground:** https://www.sabtainali.me/engo-tutorial
- **Language Documentation:** https://www.sabtainali.me/engo