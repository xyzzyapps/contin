# Contin for async JavaScript programmers

Contin looks like JavaScript. It is **CPS**: functions never return on a call stack. `return`, `await`, and `k` are the same idea as `async`/`await`, except you can store the continuation and call it twice.

```bash
go run ./cmd/contin examples/01_hello.cont
```

| JavaScript | Contin |
|---|---|
| `async function add(a, b) { return a + b; }` | `fn add(a, b) { return a + b; }` |
| `const x = await add(2, 3)` | `let x = await add(2, 3)` or `let x <- add(2, 3)` |
| `if (n > 5) { … } else { … }` | same |
| `while (n < 3) { … }` | same |
| `for (x of xs) { … }` | same |
| `() => a + b` | `(a, b) => a + b` |
| `fetch(url)` | `let body = await fetch(url)` (WASM) |
| `setTimeout(fn, ms)` | same (WASM) |
| process exit | `halt` — **CLI only**. Browser pages omit `halt` so listeners keep running. |

`<-` and `await` are the same bind. Use `await` if you think in Promises; it does **not** allocate a Promise.

## Hello

```javascript
console.log("hello, contin", halt);
```

`print` is the same builtin as `console.log`. Last argument is the continuation. `halt` stops a **CLI** process.

A page (WASM) should **not** call `halt`. Falling off the end leaves the JS event loop alive; `dom_on` / `addEventListener` still fire.

## Values

```javascript
let n = 42;
const s = "hi";
let xs = [1, 2, 3];
let user = { name: "Ada", id: 1 };
console.log(user.name, xs[0], halt);
```

`let` is a prelude macro for `var`. `const` is kernel and cannot be assigned later. `===` / `!==` are macros for `==` / `!=`.

`let x = …` is only for **pure** expressions (no calls). A call needs `await` / `<-`.

## `return` is the continuation

```javascript
fn add(a, b) {
    return a + b;
}

let sum = await add(2, 3);
console.log(sum, halt);    // 5
```

If a function uses `return` and has no parameter named `k`, Contin appends `k`. `return x` is `k(x)`. `return f(a)` is `f(a, k)`.

You can still write CPS by hand:

```javascript
fn add(a, b, k) {
    k(a + b);
}
add(2, 3, (sum) => {
    console.log(sum, halt);
});
```

`(a, b) => a + b` expands to `function(a, b) { return a + b; }` (then implicit `k`).  
`(x) => f(x)` expands to `function(x) { return f(x); }` → `f(x, k)`.

## Statements: `if` / `while` / `for`

These desugar to the existing library functions (`if`, `while`, `foreach`). Old call syntax still works.

```javascript
if (n > 5) {
    console.log("big", halt);
} else {
    console.log("small", halt);
}

let i = 0;
while (i < 3) {
    console.log(i);
    i = i + 1;
}

let s = 0;
for (x of [1, 2, 3]) {
    s = s + x;
}

for (let j = 0; j < 4; j = j + 1) {
    s = s + j;
}
```

`return` inside `if` / `while` / `for` still returns from the **enclosing function**, not from the loop callback.

## Sequential host calls

Because `return` (or later statements) is “the rest,” you do not nest callbacks:

```javascript
fn setBrush() {
    canvas_set(ctx, "strokeStyle", color);
    canvas_set(ctx, "lineWidth", width);
    return;
}
```

## Recursion (no stack)

```javascript
fn fact(n) {
    if (n <= 1) {
        return 1;
    }
    let rec = await fact(n - 1);
    return n * rec;
}
let r = await fact(5);
console.log(r, halt);  // 120
```

Deep tail recursion will not overflow the host stack.

## Pipeline

```javascript
fn double(x) { return x * 2; }
fn inc(x) { return x + 1; }
let out = await 10 |> double() |> inc();
console.log(out, halt);        // 21
```

The left value becomes the first argument of each stage.

## Escape (`callcc`) — more than Promises

```javascript
fn early(k) {
    k(99);
}
callcc(early, (v) => {
    console.log(v, halt);
});
```

`k` is a **multi-shot abort**: you may stash it and call it again (`examples/53_callcc_multishot.cont`). That is the part JS `async` cannot do.

## Search (`choice` / `fail`)

```javascript
let x = await choice([1, 2, 3]);
let y = await choice([4, 5, 6]);
if (x + y === 7) {
    console.log(x, y, halt);
} else {
    fail();
}
```

Prints `1 6`. `fail()` backtracks. See `examples/28_backtracking.cont`.

## Fibers and files

```javascript
let id = await spawn((done) => {
    console.log("a");
    done("ok");
    return;
});
let r = await join(id);
console.log(r, halt);
```

Files:

```javascript
await write_file("t.txt", "hi\n");
let s = await read_file("t.txt");
console.log(s, halt);
```

`yield`, `append_file`, `file_exists`, `list_dir`, `mkdir`, `remove_file`, `join_path`, `cwd` work as before.

## Browser (WASM)

```powershell
./web/build.ps1
python -m http.server -d web 8080
```

JS calls `continRun(source)`. Names:

| JS habit | Contin |
|---|---|
| `document.getElementById(id)` | `await document.getElementById(id)` or `await getElementById(id)` |
| `el.addEventListener(type, fn)` | `addEventListener(el, type, fn)` |
| `canvas.getContext("2d")` | `await getContext(canvas, "2d")` |
| `fetch(url)` | `let text = await fetch(url)` |
| `setTimeout(fn, ms)` | `setTimeout(fn, ms)` (schedules `fn`, continues immediately) |
| `requestAnimationFrame(fn)` | same |

Do **not** `halt` on a page. Paint: `examples/55_paint.cont`. WASM is built with **TinyGo** (`./web/build.ps1`).

## Continuation web (Seaside)

Native CLI only. `web_page` **captures** the rest of your function; the next click resumes it. Session state is ordinary locals.

```javascript
function app(session) {
    var n = 0;
    function loop() {
        var act <- web_page(function(p, done) {
            p.h1("Count: " + n);
            p.button("+", "inc");
            done();
        });
        if (act == "inc") { n = n + 1; }
        loop();
    }
    loop();
}
web_listen(8080, app, halt);
```

WebSockets: `web_ws("/ws", handler)` then `ws_recv` / `ws_send`. See `examples/59_seaside.cont` and `60_websocket.cont`.

## Macros (Sweet.js rules)

`macro` / `rule { pattern } => { template }` expand inside Contin (token stream, before parse). Same in the CLI and WASM.

```javascript
macro unless {
  rule { ($cond:expr) { $body ... } } => {
    if (!($cond)) { $body ... }
  }
}
macro def {
  rule { $name:ident ($args ...) { $body ... } } => {
    fn $name($args ...) { $body ... }
  }
}

def add(a, b) { return a + b; }
unless (done) { print(await add(1, 2), halt); }
```

`$x` — one token or a `(…)` / `{…}` group. `$x:ident` / `:lit` / `:expr`. `$x ...` — repetition. First matching rule wins. Bindings the template introduces (`var t = …`) are hygienic. Infix: `operator === left { rule { $r:expr } => { $left == $r } }`.

Procedural transformer (compile-time Contin, like Sweet.js `syntax m = function (ctx) {…}`):

```javascript
syntax hi = function (ctx, k) {
    k("print(\"hello\", halt);");
};
hi
```

See `examples/57_macros.cont`. Prelude macros (`fn`, `let`, `await`, `===`, `=>`) expand to kernel CPS only — the parser does not implement them. `if` / `while` / `for` / `return` / `<-` are compiler-only.

## Modules

```javascript
// mod_math.cont
export fn add(a, b) { return a + b; }
export const PI = 3;

// main
import { add, PI } from "./mod_math.cont";
import * as math from "./mod_math.cont";
let x = await add(PI, 2);
```

Paths are relative to the file that contains the `import`. A module runs once; only `export`ed names are imported. `examples/58_import.cont`.

## What not to write

```javascript
let x = add(1, 2);     // illegal: call in value position — use await
```

`if (x) { }` and `return x` **are** legal now.

## Next

- Numbered files `examples/01_hello.cont` … `examples/58_import.cont`
- Grammar and FFI: `SPEC.md`
- Kernel vs macros: `fn`/`let`/`await`/`=>`/`===` are prelude-only; `if`/`while`/`for`/`return`/`<-` are compiler-only
