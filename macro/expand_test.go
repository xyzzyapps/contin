package macro

import (
	"strings"
	"testing"
)

func TestUnless(t *testing.T) {
	src := `
macro unless {
  rule { ($cond:expr) { $body ... } } => {
    if (!($cond)) { $body ... }
  }
}
unless (ready) { print(1, halt); }
`
	got, err := Expand(src)
	if err != nil {
		t.Fatal(err)
	}
	got = compact(got)
	if !strings.Contains(got, "if(!") || !strings.Contains(got, "ready") || !strings.Contains(got, "print") {
		t.Fatalf("got %q", got)
	}
	if strings.Contains(got, "macro") || strings.Contains(got, "unless") {
		t.Fatalf("macro not expanded: %q", got)
	}
}

func TestDef(t *testing.T) {
	src := `
macro def {
  rule { $name:ident ($args ...) { $body ... } } => {
    fn $name($args ...) { $body ... }
  }
}
def add(a, b) { return a + b; }
`
	got, err := Expand(src)
	if err != nil {
		t.Fatal(err)
	}
	got = compact(got)
	if !strings.Contains(got, "add") || !strings.Contains(got, "return") {
		t.Fatalf("got %q", got)
	}
}

func TestHygieneSwap(t *testing.T) {
	src := `
macro swap {
  rule { ($x:ident, $y:ident) } => {
    { let t = $x; $x = $y; $y = t; }
  }
}
let t = 99;
let a = 1;
let b = 2;
swap(a, b);
print(a, b, t, halt);
`
	got, err := Expand(src)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("expanded: %s", got)
	if !strings.Contains(got, "t__h") {
		t.Fatalf("expected hygienic tmp, got %q", got)
	}
	if !strings.Contains(got, "a") || !strings.Contains(got, "b") {
		t.Fatalf("lost operands: %q", got)
	}
}

func TestPreludeLetAwaitAndEq(t *testing.T) {
	got, err := Expand(`let x = await add(1, 2); let ok = a === b;`)
	if err != nil {
		t.Fatal(err)
	}
	c := compact(got)
	if !strings.Contains(c, "varx<-add") && !strings.Contains(c, "var x <-") {
		if !strings.Contains(got, "<-") {
			t.Fatalf("await not folded: %q", got)
		}
	}
	if strings.Contains(got, "===") {
		t.Fatalf("=== not rewritten: %q", got)
	}
	if !strings.Contains(got, "==") {
		t.Fatalf("missing == : %q", got)
	}
}

func TestArrowExpand(t *testing.T) {
	got, err := Expand(`let f = (a, b) => a + b;`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "function") || !strings.Contains(got, "return") {
		t.Fatalf("got %q", got)
	}
}

func TestChainedEqEqEq(t *testing.T) {
	got, err := Expand(`let ok = a === b === c;`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "===") {
		t.Fatalf("chained === left: %q", got)
	}
	if !strings.Contains(got, "==") {
		t.Fatalf("got %q", got)
	}
}

func TestNestedArrow(t *testing.T) {
	got, err := Expand(`let f = x => y => x + y;`)
	if err != nil {
		t.Fatal(err)
	}
	n := strings.Count(got, "function")
	if n < 2 {
		t.Fatalf("nested arrows: %q", got)
	}
}

func TestAwaitElseNotEaten(t *testing.T) {
	got, err := Expand(`let x = await divide(10, 0) else (e) { print(e, halt); }`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "else") || !strings.Contains(got, "<-") {
		t.Fatalf("else dropped: %q", got)
	}
}

func TestNoMacro(t *testing.T) {
	got, err := Expand("print(1, halt);")
	if err != nil {
		t.Fatal(err)
	}
	if compact(got) != compact("print(1, halt);") {
		t.Fatalf("got %q", got)
	}
}

func TestArrowInCallWithString(t *testing.T) {
	src := `addEventListener(canvas, "mousedown", (ev, k) => { drawing = true; return; });`
	toks, err := tokenize(src)
	if err != nil {
		t.Fatal(err)
	}
	macros := map[string]*macdef{}
	ops := map[string]*macdef{}
	pre, _ := tokenize(preludeSrc)
	preM, preOps, _, _ := parseMacros(pre)
	for k, v := range preM {
		macros[k] = v
	}
	for k, v := range preOps {
		ops[k] = v
	}
	_, _, body, err := parseMacros(toks)
	if err != nil {
		t.Fatal(err)
	}
	out, err := expandToks(body, macros, ops, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := stringify(out)
	if strings.Contains(got, "function function") {
		t.Fatalf("double function: %q", got)
	}
	if !strings.Contains(got, "function(ev, k)") && !strings.Contains(got, "function(ev,k)") {
		t.Fatalf("bad arrow expand: %q", got)
	}
}

func compact(s string) string {
	return strings.Join(strings.Fields(s), "")
}
