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
git clone https://github.com/sabtain05/engo.git
cd engo
go build -o engo ./cmd/engo
```

On Windows:

```powershell
go build -o engo.exe ./cmd/engo
```

Prebuilt binaries for Windows, Linux, and macOS are attached to each [GitHub Release](https://github.com/sabtain05/engo/releases).

## CLI Commands

| Command | Description |
|---|---|
| `engo repl` | Start the interactive REPL |
| `engo run [flags] [file.eng]` | Run an Engo program (default: `main.eng`) |
| `engo fmt [-w\|-c] <file.eng>` | Format source code (`-w` writes in place, `-c` checks only) |
| `engo check [file.eng]` | Verify syntax, imports, and compilation without running |
| `engo test [path]` | Discover `*_test.eng` files and run `test_*` functions |
| `engo build [file.eng] [-o out]` | Bundle bytecode and VM into a standalone executable |
| `engo version` | Print the Engo version |

## Sandbox & Security Flags

Run untrusted scripts safely with uncatchable VM limits and file I/O restrictions:

```bash
engo run --max-steps 100000 --timeout 2s --max-collection 10000 --no-io script.eng
engo run --allow-dir ./data --max-file-size 1048576 script.eng
```

- `--max-steps N`: Stop execution after `N` VM instructions.
- `--timeout DURATION`: Stop execution after the specified duration (e.g. `500ms`, `2s`).
- `--max-collection N`: Cap list and map lengths to `N` entries.
- `--no-io`: Disable all file I/O builtins (`read_file`, `write_file`, `append_file`, `file_exists`).
- `--allow-dir DIR`: Jail all file I/O inside `DIR` (resolves symlinks and blocks `..` escapes).
- `--max-file-size BYTES`: Cap file read, write, and append size (default: 10 MiB).

## Documentation & Editor Support

- **Language Specification**: [`docs/LANGUAGE.md`](docs/LANGUAGE.md)
- **Docs Site**: [`www.sabtainali.me/engo`](www.sabtainali.me/engo)
- **VS Code Extension**: Search for **Engo Programming Language Support** (`sa-developers.engo-language`) on the Visual Studio Marketplace.

## License

MIT

---

<div align= "center">
<strong>A Sabtain Ali Production</strong>
</div>
