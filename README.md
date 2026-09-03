[![Built with Grok](https://img.shields.io/badge/Built_with-Grok-000000?style=flat&logo=xai&logoColor=white)](https://grok.com)


# Contin

A small **continuation-passing** language. Functions do not return. Every result is handed to an extra argument — the continuation, usually called `k`.

Think Scheme or Lua, with JS-looking syntax (`function`, `var`, objects, lists, plus prelude macros `fn`/`let`/`=>`) and **no call stack**. Control is data: you save, drop, or reuse `k`.

## Install

```bash
go install
# or from this repo:
go run ./cmd/contin examples/01_hello.cont
```

Requires Go 1.22+. Raylib and miniaudio need `CGO_ENABLED=1` and a C compiler. Lipgloss, fibers, and file I/O do not.

## Hello

```javascript
print("hello, contin", halt);
```

`halt` is the top-level continuation. It stops the process.

## Mental model

```javascript
function add(a, b, k) {
    k(a + b);
}

add(2, 3, function(x) {
    print(x, halt);   // 5
});
```

Nothing returns. `k(x)` **is** “return x”.

Sugar for that pattern:

```javascript
var x <- add(2, 3);
print(x, halt);
```

desugars to `add(2, 3, function(x) { … })`.

## Language kernel (compiler)

| You write | Meaning |
|---|---|
| numbers, strings, `true`/`false`/`null` | literals |
| `[1, 2]`, `{ name: "Ada" }` | lists and dicts |
| `function(a, k) { k(a); }` | closures |
| `f(x, k)` | tail call |
| `var` / `const` | bind (`const` cannot be assigned) |
| `var x <- f(a)` | CPS bind |
| `var x <- f(a) else (e) { … }` | success + failure continuations |
| `return x` | `k(x)`; desugar adds `k` if missing |
| `if (c) { } else { }` | desugars to `if` library |
| `while (c) { }` / `for (x of xs)` / `for (;;)` | desugars to `while` / `foreach` |
| `import { add } from "./m.cont"` | load exports (also `import * as m`, `import "m.cont" as m`) |
| `export function` / `export var` / `export const` | module exports |
| `a \|> f() \|> g()` | pipeline |
| `x = x + 1` | assign |
| `halt` | stop (CLI; WASM `halt` does not freeze the page) |

## Prelude macros (not in the parser)

Defined in `macro/prelude.cont`. They expand **to kernel CPS** before parse:

| You write | Expands to |
|---|---|
| `fn add(a, b) { … }` | `function add(a, b) { … }` |
| `let x = await f(a)` | `var x <- f(a)` |
| `let x = 1` | `var x = 1` |
| `await f(a)` | `f(a)` (non-tail desugar supplies `k`) |
| `a === b` / `!==` | `a == b` / `!=` |
| `(a, b) => a + b` | `function(a, b) { return a + b; }` |

`if` / `while` / `for` statements desugar to library functions. Call form still works:

```javascript
if (n > 5) {
    print("big", halt);
} else {
    print("small", halt);
}
```

## Run examples

All examples are numbered `01` … `58` in `examples/` (`mod_math.cont` is the import target for `58`).

Language intro: `01`–`14`. Cookbooks: `15`–`25`. Autodiff / GD / search: `26`–`28`. Then pythagoras through media (`29`–`44`), extra library samples (`45`–`52`), multi-shot `callcc` (`53`), `fn` (`54`), canvas paint (`55`), JS statements (`56`), macros (`57`), modules (`58`), Seaside web (`59`), WebSockets (`60`).

```bash
go run ./cmd/contin examples/08_recursion.cont
```

## Libraries (FFI)

All extra behavior is Go code registered on the interpreter host.

| Area | Entry points |
|---|---|
| Control | `if`, `while`, `foreach`, `choice`, `fail`, `try_match`, `perform`, `with_handler`, `callcc` |
| Fibers | `spawn`, `yield`, `join` |
| Files | `read_file`, `write_file`, `append_file`, `file_exists`, `list_dir`, `mkdir`, `remove_file`, `cwd`, `join_path` |
| Actors | `create_supervisor`, `fork_cont`, `run_backpressure`, `register_lock_wait` |
| State | `register_state`, `transition_to`, `emit` |
| TUI | `style`, `style_print`, `join_horizontal`, `join_vertical` (lipgloss) |
| Graphics | `ray_init`, `ray_loop`, `ray_text`, … (raylib, CGO) |
| Audio | `audio_init`, `audio_beep`, `audio_tone`, … (miniaudio, CGO) |
| DOM / canvas | `document.getElementById`, `addEventListener`, `fetch`, `setTimeout`, `requestAnimationFrame`, `canvas_*` (js/WASM). Pages should not `halt`. |
| Web (Seaside) | `web_listen`, `web_page`, `web_html`, `web_field`, `web_ws`, `ws_send`, `ws_recv` (native CLI). Continuations park per session; clicks resume them. |

## WASM

```powershell
./web/build.ps1          # TinyGo → web/contin.wasm
python -m http.server -d web 8080
```

Open `http://localhost:8080`. `continRun(source)` parses in WASM (macros expand inside Contin).

User macros (same expander as the prelude):

```javascript
macro unless {
  rule { ($cond:expr) { $body ... } } => {
    if (!($cond)) { $body ... }
  }
}
unless (ready) { print("wait", halt); }
```

```bash
go run ./cmd/contin examples/57_macros.cont
```

## Docs

- [TUTORIAL.md](TUTORIAL.md) — Learn Contin in one sitting
- [SPEC.md](SPEC.md) — language + FFI contract for implementers and agents

## License

Use as you like in this repo.
