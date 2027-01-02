# The Engo Language Specification (1.5)

Engo is a dynamically typed programming language whose programs read like English sentences. Every statement ends with a period (followed by whitespace or end-of-file) or a line break. Keywords are case-insensitive; identifiers are case-sensitive.

```engo
try.
    show 10 divided by 0.
on error as err.
    show "caught: " plus err.
end try.
```

## 1. Lexical Rules

- **Comments**: `#` starts a line comment extending to the end of the line.
- **Sentence terminators**: `.` terminates a statement only when followed by whitespace or EOF, allowing decimals (`3.14`) and qualified calls (`math.sqrt`).
- **Contextual noise words**: `named` and `called` are skipped only directly after `create variable`; `please` is skipped only at the start of a statement. Everywhere else they are ordinary identifiers.
- **Identifiers**: Start with a letter or `_`, followed by letters, digits, or `_`.

## 2. Values and Types

| Type | Examples | Notes |
|---|---|---|
| number (whole) | `42`, `-7` | 64-bit signed integer; overflow raises a runtime error |
| number (decimal) | `3.14`, `0.5` | IEEE 754 float64; displayed with a decimal point (`10.0`) |
| text | `"hello"` | Escapes: `\n`, `\t`, `\r`, `\"`, `\\`; 0-indexed by Unicode character; capped by `--max-text` (default 10 MiB) |
| boolean | `true`, `false` | |
| list | `[1, 2, 3]`, `[]` | Mutable, 0-indexed; `plus` / `+` concatenates two lists |
| map | `{"a": 1, "b": 2}`, `{}` | Mutable; keys may be text, whole numbers, or booleans; displayed in sorted key order |
| nothing | `nothing` | Explicit empty value |

- **Uninitialized variables**: Reading a variable that has never been assigned a value raises a runtime error.
- **Truthiness**: `nothing`, `false`, `0`, `0.0`, `""`, `[]`, and `{}` are false; all other values are true.
- **Equality**: `equals` and `is not equal to` compare lists and maps structurally (deep equality). Whole and decimal numbers with equal numeric value (`2` and `2.0`) are equal.

## 3. Operators

| Category | Forms |
|---|---|
| Arithmetic | `plus` (`+`), `minus` (`-`), `times` (`*`), `divided by` (`/`), `modulo` |
| Comparison | `equals`, `is not equal to`, `is greater than`, `is less than`, `is at least`, `is at most` |
| Logical | `and`, `or`, `not` |
| Unary | `-x`, `not x` |
| Indexing | `list[i]`, `map[key]`, `text[i]` |

Division or modulo by zero raises a runtime error.

## 4. Statements

| Statement | Forms |
|---|---|
| Declare | `create variable named x.` / `create variable named x set to <value>.` (also `called`, `make dynamic field x ...`) |
| Assign | `x is now <value>.` (also `x set to <value>.`) |
| Index assign | `items[0] is now <value>.` / `user["age"] is now <value>.` |
| Print | `show <value>.` |
| Input | `ask <prompt>` (expression; writes prompt without newline and reads one line) |
| Condition | `check if <cond>.` ... `otherwise check if <cond>.` ... `otherwise.` ... `end check.` (also `in case that`) |
| While loop | `repeat while <cond>.` ... `end repeat.` |
| Until loop | `repeat until <cond>.` ... `end repeat.` |
| For-each loop | `for each item in <collection>.` ... `end each.` (iterates over list elements, text characters, or sorted map keys) |
| Error handling | `try.` ... `on error [as err].` ... `end try.` |
| Raise error | `raise <expr>.` |
| Function def | `define name.` / `define name with a and b.` ... `end define.` |
| Return | `give back <value>.` / `give back.` (valid only inside functions) |
| Function call | `call name.` / `call name with 1 and 2.` / `call module.name with ...` |
| Import | `use "math".` / `use "helpers.eng".` / `use "helpers.eng" as h.` |

`stop here.` closes any open block except the `try` half before `on error`. A `check if / otherwise check if / otherwise` chain shares one `end check.`.

## 5. Error Handling and Sandbox Security

- Runtime errors include source line information, imported module file paths (including inside standalone bundles), and a call stack trace when raised inside functions.
- `try. ... on error [as err]. ... end try.` catches ordinary runtime errors (including `raise`, division by zero, index bounds, and missing files).
- **Uncatchable limits**: VM resource caps (`--max-steps`, `--timeout`, `--max-collection`, `--max-text`, `--max-output` / `MaxOutputBytes` in embedded `pkg/engo` sandboxes, stack/frame overflow) and security policy violations (`--no-io`, `--allow-dir` escapes) cannot be caught by `try ... on error`.
- `--timeout` interrupts both busy loops and `time.sleep`.
- **File I/O & Import policy**:
  - Default maximum file size is 10 MiB (`--max-file-size` overrides).
  - `--no-io` disables `read_file`, `write_file`, `append_file`, `file_exists`, `sys.env`, and local `use` file imports (stdlib modules remain available).
  - `--allow-dir DIR` resolves symlinks (including dangling symlinks and parent paths for new files), blocks Windows UNC paths and reserved device names, and rejects any file I/O or `use` import outside `DIR`.
  - Empty paths, null bytes, and reading directories are rejected.

## 6. Standard Library

### Core Builtins
- **Collections**: `length(v)`, `push(list, item)`, `pop(list)`, `remove(list, index)`, `slice(seq, start, end)`, `contains(container, item)`, `keys(map)`, `values(map)`, `has_key(map, key)`, `get(map, key, fallback)`, `delete(map, key)`, `range(start, end)`
- **Types & conversions**: `type_of(v)`, `to_text(v)`, `to_number(v)`
- **File I/O**: `read_file(path)`, `write_file(path, content)`, `append_file(path, content)`, `file_exists(path)`

### `math`
`math.abs(x)`, `math.floor(x)`, `math.ceil(x)`, `math.round(x)`, `math.round_to(x, places)`, `math.format(x, places)`, `math.sqrt(x)`, `math.pow(base, exp)`, `math.min(a, b)`, `math.max(a, b)`, `math.pi()`

### `text`
`text.upper(s)`, `text.lower(s)`, `text.trim(s)`, `text.split(s, sep)`, `text.join(list, sep)`, `text.replace(s, old, new)`, `text.starts_with(s, prefix)`, `text.ends_with(s, suffix)`, `text.index_of(s, sub)`, `text.repeat(s, count)`, `text.chars(s)`

### `time`
`time.now()`, `time.now_ms()`, `time.format(unixSeconds, layout)`, `time.sleep(ms)`
(`layout` accepts `"date"`, `"datetime"`, `"rfc3339"`, or a Go time layout string in UTC; `time.sleep` accepts `0` to `60000` ms and respects `--timeout`.)

### `sys`
`sys.args()`, `sys.env(key)`, `sys.read_line()`, `sys.exit(code)`
(`sys.env` is disabled under `--no-io`; `sys.exit` accepts `0` to `255` and terminates immediately with that exit code.)

### `json`
`json.parse(s)`, `json.stringify(v)`
(Parses JSON text into native Engo values and serializes Engo values to compact JSON with nesting depth capped at 64; available under `--no-io`.)

### `dom`
`dom.select(sel)`, `dom.select_all(sel)`, `dom.create(tag)`, `dom.append(parent, child)`, `dom.remove(el)`, `dom.clear(el)`, `dom.set_text(el, text)`, `dom.get_text(el)`, `dom.set_html(el, html)`, `dom.get_value(el)`, `dom.set_value(el, val)`, `dom.set_attr(el, name, val)`, `dom.get_attr(el, name)`, `dom.set_style(el, prop, val)`, `dom.add_class(el, cls)`, `dom.remove_class(el, cls)`, `dom.toggle_class(el, cls)`, `dom.on(el, event, handler)`, `dom.set_title(title)`, `dom.render(target, spec)`
(Available in browser WASM mounts via `EngoWasm.mount` / `EngoWasm.run(..., { dom: true })` and in Go SSR/testing via `engo.Mount` + `WithMemoryDOM()`.)

## 7. Modules

- `use "math".`, `use "text".`, `use "time".`, `use "sys".`, `use "json".`, and `use "dom".` declare standard library modules.
- `use "helpers.eng".` loads a local file relative to the importing file into the current namespace (enforcing `--no-io` and `--allow-dir`).
- `use "helpers.eng" as h.` prefixes imported functions as `h.<name>`.
- Circular imports are rejected; duplicate imports of the same file are loaded once.

## 8. CLI Reference

- `engo repl` — interactive shell (`help`, `reset`, `quit`/`exit`)
- `engo run [--max-steps N] [--timeout D] [--max-collection N] [--max-text N] [--max-output B] [--no-io] [--allow-dir DIR] [--max-file-size B] [file.eng] [args...]`
- `engo fmt [-w|-c] <file.eng>...` — format source files (preserving multiline string literals)
- `engo check [file.eng ...]` — validate syntax, imports, and bytecode compilation across one or more files
- `engo test [path] [-run pattern]` — discover `*_test.eng` files and execute matching zero-argument `test_*` functions
- `engo build [file.eng] [-o out]` — bundle compiled bytecode with the VM into one standalone executable
- `engo lsp` — start the built-in JSON-RPC 2.0 Language Server over stdio (diagnostics, hover, completion, go-to-definition, document symbols, and native `textDocument/formatting`)
- `engo version` — print version (`--version`, `-v`)

## 9. Stability Guarantee

Starting with **1.0.0**, Engo follows semantic versioning. No breaking changes to documented syntax, runtime semantics, standard library signatures, or CLI flags will be introduced without a major version bump (`2.0.0`).
