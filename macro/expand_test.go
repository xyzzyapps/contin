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
	if got != compact("fn add(a, b){return a + b;}") && !strings.HasPrefix(got, "fn add") {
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

func TestNoMacro(t *testing.T) {
	got, err := Expand("print(1, halt);")
	if err != nil {
		t.Fatal(err)
	}
	if compact(got) != compact("print(1, halt);") {
		t.Fatalf("got %q", got)
	}
}

func compact(s string) string {
	return strings.Join(strings.Fields(s), "")
}
