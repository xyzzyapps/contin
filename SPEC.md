# Contin specification

For language implementers, FFI authors, and coding agents. End users should start with README.md and TUTORIAL.md.

## 1. Design invariants

1. **No returns.** A Contin function never produces a Go/C-style return value. The last parameter (by convention `k`) is a closure. Delivering a result means **calling** `k`.
2. **Every Contin-to-Contin call is a tail call.** The interpreter trampolines thunks so language recursion does not grow the Go stack.
3. **Activation records are heap closures.** Unused continuations are garbage.
4. **Syntax is tiny.** Control flow beyond application is a library. Statement `if`/`while`/`for` desugar to that library. Keywords (kernel): `function`, `var`, `const`, `return`, `if`, `else`, `while`, `for`, `of`, `import`, `export`, `true`, `false`, `null`.  
Macros (prelude, expand to kernel CPS): `fn` → `function`; `let`/`await` → `var` / `<-`; `===`/`!==` → `==`/`!=`; `=>` → `function`.
5. **FFI is continuation-shaped.** A Go builtin takes `args []Value` whose **last** element is usually a continuation. It must eventually `Host.Apply` / `Host.Cont` that continuation (or `halt` / `Fail`).

## 2. Kernel syntax

```
program     := stmt*
stmt        := fndecl | varstmt | assign | return | ifstmt | whilestmt | forstmt | import | export | block | exprstmt
fndecl      := "function" ident "(" idents ")" block
varstmt     := ("var" | "const") (ident | "(" idents ")") ("=" | "<-") expr [ "else" "(" ident ")" stmt ]
return      := "return" [ expr ]
ifstmt      := "if" "(" expr ")" stmt [ "else" stmt ]
whilestmt   := "while" "(" expr ")" stmt
forstmt     := "for" "(" ident "of" expr ")" stmt
             | "for" "(" [stmt] expr? ";" [stmt] ")" stmt
import      := "import" string [ "as" ident ]
             | "import" "{" idents "}" "from" string
             | "import" "*" "as" ident "from" string
export      := "export" (fndecl | varstmt)
assign      := (ident | member | index) "=" expr
block       := "{" stmt* "}"
exprstmt    := expr
expr        := pipe | or | and | eq | rel | add | mul | unary | postfix | primary
pipe        := expr "|>" call
call        := expr "(" expr,* ")"
primary     := ident | number | string | true | false | null
             | "function" "(" idents ")" block
             | "[" expr,* "]" | "{" (ident ":" expr),* "}" | "(" expr ")"
```

Comments: `//` to end of line, `/* */`.

### 2.1 Desugaring (normative)

**CPS bind**

```
var x <- f(a, b)
<rest>
```

→ `f(a, b, function(x) { <rest> })`

**Dual continuation**

```
var x <- f(a) else (e) { <fail> }
<rest>
```

→ `f(a, function(x) { <rest> }, function(e) { <fail> })`

**Pipeline**

```
var y <- v |> f() |> g(1)
```

→ `f(v, function(r1) { g(r1, 1, function(y) { … }) })`

The piped value is the **first** argument of each stage; extra arguments follow; the continuation is last.

**Anonymous IIFE**

`function(k) { … }(cont)` is a call whose callee is a function expression.

**`return` and implicit `k`**

If a function body contains `return`, and no parameter is named `k`, desugar appends parameter `k`.

- `return;` → `k(null)`
- `return x;` (pure) → `k(x)`
- `return f(a);` → `f(a, k)`

Arrows, `fn`, `let`, `await`, and `===` are **not** parsed here; see §2.2. After expansion, `(a, b) => a + b` is `function(a, b) { return a + b; }`, then implicit `k` makes `function(a, b, k) { k(a + b); }`. `(x) => f(x)` is `function(x) { return f(x); }` → `function(x, k) { f(x, k); }`.

`const` is `var` that rejects later assign.

**`if` / `while` / `for` statements** desugar to the `if`, `while`, and `foreach` host functions. `if (c) { … } else { … }` still uses zero-arg arm closures; rest-splicing skips an arm whose last statement is `return` / `k(…)`.  
`while (c) { body }` → `while(function(ck){ ck(c); }, function(done){ body; done(); }, k)`.  
`for (x of xs) { body }` → `foreach`. C-style `for` is init + `while` + step. Call form `if(c, thenFn, elseFn)` and `while(test, body, k)` remain valid (comma after the first argument).

On **js/wasm**, `halt` does not freeze the page: listeners keep running. CLI `halt` still stops the process. Aliases: `document.getElementById`, `getElementById`, `addEventListener`, `getContext`, `fetch`, `setTimeout`, `requestAnimationFrame`, `console.log` (= `print`).

WASM is produced by **TinyGo** (`tinygo build -target wasm`). CGO libraries (raylib, miniaudio) and lipgloss are stubbed in that build.

### 2.2 Sweet.js-style rule macros

The parser expands macros before kernel parse (`contin/macro`). Syntax:

```
macro <name> {
  rule { <pattern> } => { <template> }
}
```

- `$name` — one token or a delimited group
- `$name:ident` / `$name:lit` / `$name:expr`
- `$name ...` — zero or more of the preceding pattern (comma skipped between `$name:ident ...`)
- `syntax` is an alias of `macro`; `case` of `rule`; `#{ … }` is the same as `{ … }` after `=>`
- `operator === left { rule { $r:expr } => { $left == $r } }` — infix; `$left` is the left operand. Chained `===` is left-associative (`(a==b)==c`). `=>` is rewritten in the expander (not a user `operator`).
- Introduced `let`/`var`/`const`/`fn` names in a template are **hygienic** (renamed so they do not capture or collide with the use site)
- Procedural: `syntax name = function (ctx, k) { k("contin source…"); };` — compile-time Contin; `ctx` is the argument text; `k` receives replacement source
- `takeExpr` stops at `else`, so `let x = await f() else (e) { … }` keeps the kernel `else` clause

**Prelude** (`macro/prelude.cont`) is the only implementation of `fn`, `let`, `await`, `===` / `!==`, and `=>`. They expand to kernel CPS (`function`, `var`, `<-`, `==`, library calls). The parser does not accept those forms. `if` / `while` / `for` / `return` / implicit `k` / `<-` rest-splicing are compiler-only.

`macro` is not a runtime form. After expansion, the program is ordinary Contin.

### 2.3 Modules

Resolved at run time relative to the importing file (`VM.Dir`). Each file is loaded once; its top-level runs in a fresh prelude environment. Only `export`ed names are visible to importers.

```
export fn add(a, b) { return a + b; }
import { add } from "./mod.cont";
import * as m from "./mod.cont";
import "./mod.cont";              // bind all exports
import "./mod.cont" as m;         // namespace object
```

Cycles are an error. Imported closures keep the module environment. Do not `halt` in a module body.

**Falling off a function** with `return` threads preceding calls as non-tail, so

```
fn setBrush() {
    canvas_set(ctx, "strokeStyle", color);
    canvas_set(ctx, "lineWidth", width);
    return;
}
```

is sequential CPS, not nested callbacks.

## 3. Values

| Tag | Contin | Go FFI |
|---|---|---|
| null | `null` | `interp.Null{}` |
| bool | `true`/`false` | `interp.Bool` |
| number | IEEE float | `interp.Number` (float64) |
| string | `"…"` | `interp.String` |
| list | `[…]` | `*interp.Array` |
| dict | `{ k: v }` | `*interp.Object` |
| closure | `function` | `*interp.Closure` |
| builtin | host | `*interp.Builtin` |

Truthiness: `null` and `false` and `0` and `""` are false; everything else is true (including empty list/dict).

Member `obj.field` and index `arr[i]` are pure (not calls). Missing index **read** → `null`.  
`obj.field = v` mutates the dict. `arr[i] = v` mutates in place (`i == len` appends; `i` out of range is an error).  
`name = v` updates an existing binding; assigning an **undefined** name is an error (`var` introduces bindings).

`&&` / `||` in value position **short-circuit** (right side is not evaluated if not needed). The prelude builtins `and` / `or` still see already-evaluated arguments.

**`if` tails.** Statements after `if(cond, then, else)` are spliced into both arms. A function-literal arm has `<rest>` appended to its body. A non-literal arm `thenFn` is wrapped as `function() { thenFn(function(){ <rest> }); }` (`thenFn` must invoke that 0-arg continuation).

## 4. Evaluation

The machine is a trampoline:

```
type Thunk func() Thunk
for t != nil && !halted { t = t() }
then drain VM.ready (fiber queue) until empty or halt
```

- **Pure expr:** literals, vars, arith, objects, lists, members. **Calls are illegal in value position** except as the callee/args of another call or a `<-` bind.
- **Statement `f(...)` in tail position:** apply `f` to evaluated args (no extra `k` inserted).
- **Statement `f(...)` not in tail:** desugar inserts `function(_dummy) { <rest> }` as the last argument.
- **`halt`:** run `Host.Defer` callbacks LIFO, then stop. Ready fibers are **not** drained after halt.

Operators `+ - * / % == != < > <= >= && || !` on pure values; `+` concatenates if either side is a string.

## 5. Primitive host functions (prelude)

Always present, no plugin required:

`add sub mul div mod eq ne lt gt le ge and or sqrt neg not id len get push print halt callcc if`

**`if(cond, thenFn, elseFn)`**  
`thenFn` and `elseFn` are **zero-argument** closures. The selected one is applied with `[]`. If `if` appears as a non-tail statement, the desugarer copies `<rest>` into **both** function bodies.

**`callcc(f, k)`** applies `f(jump)` where `jump` is a **multi-shot aborting continuation**. `jump(v)` delivers `v` to `k` and discards any extra continuation (code after `jump(...)` does not run). `jump` may be stored and invoked again.

**`print(…, k)`** writes args joined by space, then `k(null)`.

**`halt(…)`** ignores args, runs defers, stops.

## 6. FFI contract (Go)

```
h.Def("name", func(args []interp.Value) interp.Thunk)
h.Cont(k, v)           // apply k to one value; 0-param closures ignore v
h.VM.Pump(t)           // trampoline; DOM events re-enter here
h.Apply(fn, args)      // apply closure or builtin
h.Fail(err)            // abort process
h.Enqueue / Dequeue    // fiber ready queue
h.Defer(fn)            // run on halt
h.Print(...)           // write VM.Out
```

Helpers: `AsNum`, `AsStr`, `AsObj`, `AsArr`, `ObjOf`, `ArrOf`, `SplitK` (splits last arg as `k`).

**Rules for agents adding FFI**

1. Last argument is the success continuation unless the function documents dual `ok, err`.
2. Never block the Go trampoline except in documented cases (`audio_beep` sleeps; `ray_loop` owns the OS frame loop).
3. Do not grow the Go stack with Contin-level recursion; return a `Thunk`.
4. Dual-bind libraries (`divide`, `verify_*`) take `(…, ok, err)` when `else` is used.
5. CGO libraries (`ray_*`, `audio_*`) must exist as stubs when `CGO_ENABLED=0`.
6. `js && wasm` stubs lipgloss; TinyGo builds omit CGO media. Register DOM only for that target.

Register from `lib.Install` via `vm.Plugin`.

## 7. Standard library (plugins)

### 7.1 Control

| Name | Shape |
|---|---|
| `while(test, body, k)` | `test(ck)` delivers a bool; `body(done)` then loops |
| `foreach(arr, body, k)` | `body(item, next)` |
| `choice(arr, k)` | `k(elem)` for each candidate; `fail()` backtracks. Search example: `examples/28_backtracking.cont` (4-queens). Dual-number AD / gradient descent are user-level (`examples/26_autodiff.cont`, `27_gradient_descent.cont`), not FFI. |
| `try_match(val, tag, ok, fail)` | `val.tag == tag` then `ok(val)` else `fail()` |
| `perform(tag, payload…, resume)` | algebraic effect |
| `with_handler({Tag: fn}, body, k)` | `body(done)` |
| `with_resource(res, body, k)` | `body(res, k)`; prints close on halt |
| `open_file(path, k)` | fake file object `{path, bytes}` |
| `divide(a, b, ok, err?)` | err if `b == 0` |

### 7.2 Fibers

Cooperative. `spawn` enqueues a fiber; `join` parks until `done`; `yield` switches.

| Name | Shape |
|---|---|
| `spawn(body, k)` | `body(done)`; `k(id)` |
| `yield(k)` | later `k(null)` |
| `join(id, k)` | `k(result)` when fiber calls `done(result)` |

### 7.3 Files

`read_file`, `write_file`, `append_file`, `file_exists`, `list_dir`, `mkdir`, `remove_file`, `cwd`, `join_path` — last arg `k`, errors via `Fail`.

### 7.4 Actors / state / memory

`create_supervisor(policy, max, work, ok, fault)` — `work(k_restart, k_ok)`.  
`fork_cont(b1, b2, …, joinK)`.  
`register_state`, `transition_to`, `emit`.  
`borrow(owned, k)` — `k(ref, restore)`.  
`with_lease(id, ttl, hb, k)`.  
`shadow(canary, primary, payload, k)` — canary is `Enqueue`d on the cooperative queue (not a Go goroutine). `halt` still drops remaining fibers.  
`gc_safepoint(k)`.

### 7.5 Media

Lipgloss: `style`, `style_print`, `join_horizontal`, `join_vertical`.  
Raylib / miniaudio: see README; CGO required for real devices.

### 7.6 DOM (js/wasm)

Handles are dicts `{_hid: n}` pointing at a JS value.

| Name | Shape |
|---|---|
| `dom_by_id(id, k)` | `k(el)` |
| `dom_create(tag, k)` | `k(el)` |
| `dom_append(parent, child, k)` | |
| `dom_set_text(el, text, k)` | |
| `dom_get_value(el, k)` | `k(string)` |
| `dom_set_attr(el, name, value, k)` | |
| `dom_on(el, event, handler, k)` | `handler(ev)` or `handler(ev, done)` |
| `canvas_get_context(canvas, [type], k)` | `k(ctx)` |
| `canvas_set(ctx, prop, value, k)` | fillStyle, lineWidth, … |
| `canvas_fill_rect` / `canvas_clear_rect` | `ctx, x, y, w, h, k` |
| `canvas_begin_path` / `move_to` / `line_to` / `stroke` / `fill` / `arc` | |

Event objects: `offsetX`, `offsetY`, `button`, `dataColor`, `dataSize`, `id`. Host `Pump` re-enters the trampoline from JS listeners.

### 7.7 Continuation web (native CLI)

Seaside-style: `web_listen` owns the OS accept loop (documented trampoline park, like `ray_loop`). Each browser session gets a cookie and a captured `web_page` continuation. A click POSTs `_act`; the matching continuation is resumed with the button value. WASM stubs fail.

| Name | Shape |
|---|---|
| `web_listen(port, app, k)` | `app(session)` once per new session; parks forever (k unused until process halt) |
| `web_page(builder, k)` | `builder(page, done)`; after `done()`, HTML is sent and `k(action)` runs on the next click |
| `web_html([status,] body, k)` | raw HTML response |
| `web_text(body, k)` | `text/plain` |
| `web_redirect(url, k)` | 303 |
| `web_field(name, k)` | last POST field from the current request |
| `web_ws(path, handler, k)` | register before listen; `handler(conn)` |
| `ws_send(conn, data, k)` | text frame |
| `ws_recv(conn, k)` | parks; `k(null)` on close |
| `ws_close(conn, k)` | |

Page object: `title`, `css`, `html`, `text`, `h1`, `h2`, `p`, `br`, `button(label, value)`, `callback(label, fn)`, `link(label, value)`, `field(name, value)`. Examples: `59_seaside.cont`, `60_websocket.cont`.

## 8. Errors

Host `Fail` sets `vm.err` and `halted`. Undefined identifier, call in value position, non-function apply, arity mismatch on **closures** (not builtins) are errors. `halt` inside an imported module is an import error (`module called halt`). Import cycles error.

## 9. Agent checklist

When generating Contin:

- Every user function that “returns” must take `k` and call it, or use `return` (desugar adds `k`).
- Use `var x <- f(…)` or `let x = await f(…)` when `f` is effectful — never `var x = f(…)`.
- `if (c) { … } else { … }` is the statement form (compiler). `if(c, thenFn, elseFn)` is the library call.
- CLI programs end with `halt`. Browser/WASM programs omit `halt`. Do not `halt` in a module body.
- Do not invent **kernel** keywords. New syntax = prelude/`macro`; new effects = FFI `h.Def`.
- `fn`/`let`/`await`/`=>`/`===` exist only after macro expansion; do not rely on the parser accepting them unexpanded.
