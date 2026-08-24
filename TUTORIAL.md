# Learn Contin in Y minutes

Contin is a tiny language where **functions never return**. You pass `k` — “what to do with the result.”

```bash
go run ./cmd/contin examples/01_hello.cont
```

## Hello

```javascript
print("hello, contin", halt);
```

`halt` means stop. `print` takes values plus a continuation.

## Values

```javascript
var n = 42;
var s = "hi";
var xs = [1, 2, 3];
var user = { name: "Ada", id: 1 };
print(user.name, xs[0], halt);
```

Lists and dicts are first-class. `var x = …` is only for **pure** expressions (no calls).

## Continuations are returns

```javascript
function add(a, b, k) {
    k(a + b);
}

add(2, 3, function(sum) {
    print(sum, halt);    // 5
});
```

The last parameter is always “the rest of the program.”

## Bind sugar (`<-`)

```javascript
var sum <- add(2, 3);
print(sum, halt);
```

Same as the nested `function(sum) { … }` above. Use `<-` whenever the right-hand side **calls** something.

Failure continuation:

```javascript
var q <- divide(10, 0) else (err) {
    print(err, halt);
};
print(q, halt);
```

## Closures

```javascript
function make_adder(n, k) {
    k(function(x, k2) { k2(x + n); });
}
var add5 <- make_adder(5);
var y <- add5(10);
print(y, halt);          // 15
```

## Branching is a function

There is no `if` **statement**. `if` is a library that picks a zero-arg closure:

```javascript
if(n > 5,
    function() { print("big", halt); },
    function() { print("small", halt); }
);
```

## Recursion (no stack)

```javascript
function fact(n, k) {
    if(n <= 1, function() {
        k(1);
    }, function() {
        var rec <- fact(n - 1);
        k(n * rec);
    });
}
fact(5, function(r) { print(r, halt); });  // 120
```

Deep tail recursion will not overflow the host stack.

## Pipeline

```javascript
function double(x, k) { k(x * 2); }
function inc(x, k) { k(x + 1); }
var out <- 10 |> double() |> inc();
print(out, halt);        // 21
```

The left value becomes the first argument of each stage.

## Escape (`callcc`)

```javascript
function early(k) {
    k(99);
}
callcc(early, function(v) {
    print(v, halt);
});
```

`jump` (here `k`) is a **multi-shot abort**: `k(99)` delivers 99 to the consumer and does not run code after the invoke. You may stash `k` and call it again (`examples/53_callcc_multishot.cont`).

## Loops as libraries

```javascript
foreach([1, 2, 3], function(item, next) {
    print(item);
    next();
}, halt);
```

```javascript
var n = 0;
while(function(ck) { ck(n < 3); }, function(done) {
    print(n);
    n = n + 1;
    done();
}, halt);
```

## Search (`choice` / `fail`)

```javascript
var x <- choice([1, 2, 3]);
var y <- choice([4, 5, 6]);
if(x + y == 7, function() {
    print(x, y, halt);
}, function() {
    fail();
});
```

Prints `1 6`. `fail()` backtracks. A larger search (4-queens) is `examples/28_backtracking.cont`.

Forward-mode autodiff uses dual numbers `{ v, d }`; gradient descent steps `x = x - lr * r.d`. See `examples/26_autodiff.cont` and `examples/27_gradient_descent.cont`.

## Fibers

```javascript
spawn(function(done) {
    print("a");
    done("ok");
}, function(id) {
    var r <- join(id);
    print(r, halt);
});
```

`yield(k)` switches to another fiber, later calling `k`.

## Files

```javascript
var _ <- write_file("t.txt", "hi\n");
var s <- read_file("t.txt");
print(s, halt);
```

Also: `append_file`, `file_exists`, `list_dir`, `mkdir`, `remove_file`, `join_path`, `cwd`.

## Tagged match

```javascript
try_match(val, "User", function(u) {
    print(u.name, halt);
}, function() {
    print("nope", halt);
});
```

Matches `val.tag == "User"`.

## What not to write

```javascript
var x = add(1, 2);     // illegal: call in value position
if (x) { }             // illegal: no if statement
return x;              // illegal: no return keyword
```

Do this instead: `var x <- add(1, 2);` and `if(x, function(){…}, function(){…})`.

## Next

- Numbered files `examples/01_hello.cont` … `examples/53_callcc_multishot.cont`
- Full grammar and FFI rules in `SPEC.md`
