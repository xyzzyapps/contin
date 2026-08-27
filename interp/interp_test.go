package interp_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"contin/desugar"
	"contin/interp"
	"contin/lib"
	"contin/parser"
)

func run(t *testing.T, src string) string {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	prog = desugar.Program(prog)
	var buf bytes.Buffer
	vm := interp.New()
	vm.Out = &buf
	lib.Install(vm)
	if err := vm.Run(prog); err != nil {
		t.Fatalf("run: %v", err)
	}
	return buf.String()
}

func TestPythagorasExplicit(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "examples", "29_pythagoras.cont"))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, string(src))
	if strings.TrimSpace(got) != "5" {
		t.Fatalf("got %q", got)
	}
}

func TestBind(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "examples", "45_bind.cont"))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, string(src))
	if strings.TrimSpace(got) != "5" {
		t.Fatalf("got %q", got)
	}
}

func TestFact(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "examples", "30_fact.cont"))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, string(src))
	if strings.TrimSpace(got) != "3628800" {
		t.Fatalf("got %q", got)
	}
}

func TestCallcc(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "examples", "46_callcc.cont"))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, string(src))
	if strings.TrimSpace(got) != "3" {
		t.Fatalf("got %q", got)
	}
}

func TestFnAlias(t *testing.T) {
	got := runFile(t, "54_fn.cont")
	if strings.TrimSpace(got) != "5" {
		t.Fatalf("got %q", got)
	}
}

func TestReturnImplicitK(t *testing.T) {
	got := run(t, `
fn add(a, b) { return a + b; }
let x <- add(2, 3);
print(x, halt);
`)
	if strings.TrimSpace(got) != "5" {
		t.Fatalf("got %q", got)
	}
}

func TestArrowAndEqEqEq(t *testing.T) {
	got := run(t, `
const n = 3;
let eq <- ((a, b) => a === b)(n, 3);
print(eq, halt);
`)
	if strings.TrimSpace(got) != "true" {
		t.Fatalf("got %q", got)
	}
}

func TestConstAssign(t *testing.T) {
	prog, err := parser.Parse(`const n = 1; n = 2; print(n, halt);`)
	if err != nil {
		t.Fatal(err)
	}
	prog = desugar.Program(prog)
	vm := interp.New()
	lib.Install(vm)
	if err := vm.Run(prog); err == nil {
		t.Fatal("expected assign to const error")
	}
}

func TestImport(t *testing.T) {
	got := runFile(t, "58_import.cont")
	if strings.TrimSpace(got) != "5 2" {
		t.Fatalf("got %q", got)
	}
}

func TestSweetMacros(t *testing.T) {
	got := runFile(t, "57_macros.cont")
	if strings.TrimSpace(got) != "5" {
		t.Fatalf("got %q", got)
	}
}

func TestMacroHygiene(t *testing.T) {
	got := run(t, `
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
`)
	if strings.TrimSpace(got) != "2 1 99" {
		t.Fatalf("got %q", got)
	}
}

func TestSyntaxTransformer(t *testing.T) {
	got := run(t, `
syntax hi = function (ctx, k) {
    k("print(\"hi\", halt);");
};
hi
`)
	if strings.TrimSpace(got) != "hi" {
		t.Fatalf("got %q", got)
	}
}

func TestAwaitAndStatements(t *testing.T) {
	got := runFile(t, "56_js_stmt.cont")
	if strings.TrimSpace(got) != "5 10 3 12" {
		t.Fatalf("got %q", got)
	}
}

func TestIfReturn(t *testing.T) {
	got := run(t, `
fn max(a, b) {
    if (a > b) {
        return a;
    }
    return b;
}
let m = await max(2, 9);
console.log(m, halt);
`)
	if strings.TrimSpace(got) != "9" {
		t.Fatalf("got %q", got)
	}
}

func TestSequentialCalls(t *testing.T) {
	got := run(t, `
fn bump(x, k) { k(x + 1); }
fn two() {
    bump(1);
    bump(2);
    return;
}
two(function(_) { print("ok", halt); });
`)
	if strings.TrimSpace(got) != "ok" {
		t.Fatalf("got %q", got)
	}
}

func TestCallccAbort(t *testing.T) {
	got := runFile(t, "10_callcc.cont")
	if strings.TrimSpace(got) != "99" {
		t.Fatalf("got %q", got)
	}
}

func TestCallccMultiShot(t *testing.T) {
	got := runFile(t, "53_callcc_multishot.cont")
	if strings.TrimSpace(got) != "3" {
		t.Fatalf("got %q", got)
	}
}

func TestDivideElse(t *testing.T) {
	got := runFile(t, "31_divide.cont")
	if !strings.Contains(got, "Failed:") {
		t.Fatalf("got %q", got)
	}
}

func TestEffects(t *testing.T) {
	got := runFile(t, "51_effects.cont")
	if strings.TrimSpace(got) != "Ada [1, 2, 3]" {
		t.Fatalf("got %q", got)
	}
}

func TestChoice(t *testing.T) {
	got := runFile(t, "11_choice.cont")
	if strings.TrimSpace(got) != "1 6" {
		t.Fatalf("got %q", got)
	}
}

func TestJoin(t *testing.T) {
	got := runFile(t, "47_join.cont")
	if strings.TrimSpace(got) != "Ada dark" {
		t.Fatalf("got %q", got)
	}
}

func TestPipe(t *testing.T) {
	got := runFile(t, "32_pipe.cont")
	if strings.TrimSpace(got) != "saved:Ada" {
		t.Fatalf("got %q", got)
	}
}

func TestLabel(t *testing.T) {
	got := runFile(t, "33_label.cont")
	if strings.TrimSpace(got) != "escaped" {
		t.Fatalf("got %q", got)
	}
}

func TestUsing(t *testing.T) {
	got := runFile(t, "35_using.cont")
	if !strings.Contains(got, "hello from log.txt") || !strings.Contains(got, "closed") {
		t.Fatalf("got %q", got)
	}
}

func TestGenerator(t *testing.T) {
	got := runFile(t, "34_generator.cont")
	if strings.TrimSpace(got) != "0\n1\n2\ndone" {
		t.Fatalf("got %q", got)
	}
}

func TestMatch(t *testing.T) {
	got := runFile(t, "48_match.cont")
	if strings.TrimSpace(got) != "Ada" {
		t.Fatalf("got %q", got)
	}
}

func runFile(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join("..", "examples")
	src, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return runDir(t, string(src), dir)
}

func runDir(t *testing.T, src, dir string) string {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	prog = desugar.Program(prog)
	var buf bytes.Buffer
	vm := interp.New()
	vm.Out = &buf
	vm.Dir = dir
	lib.Install(vm)
	if err := vm.Run(prog); err != nil {
		t.Fatalf("run: %v", err)
	}
	return buf.String()
}

func TestSupervise(t *testing.T) {
	got := runFile(t, "49_supervise.cont")
	if !strings.Contains(got, "supervisor restart") || !strings.Contains(got, "healthy") {
		t.Fatalf("got %q", got)
	}
}

func TestStateMachine(t *testing.T) {
	got := runFile(t, "50_statemachine.cont")
	if !strings.Contains(got, "flee 10") {
		t.Fatalf("got %q", got)
	}
}

func TestDeliberate(t *testing.T) {
	got := runFile(t, "36_deliberate.cont")
	if strings.TrimSpace(got) != "42" {
		t.Fatalf("got %q", got)
	}
}

func TestBackpressure(t *testing.T) {
	got := runFile(t, "37_backpressure.cont")
	if !strings.Contains(got, "processed 1") || !strings.Contains(got, "processed 3") {
		t.Fatalf("got %q", got)
	}
}

func TestWatchdog(t *testing.T) {
	got := runFile(t, "38_watchdog.cont")
	if !strings.Contains(got, "deadlock-path") {
		t.Fatalf("got %q", got)
	}
}

func TestBorrowLib(t *testing.T) {
	got := runFile(t, "52_borrow.cont")
	if !strings.Contains(got, "16") {
		t.Fatalf("got %q", got)
	}
}

func TestShadowLib(t *testing.T) {
	got := runFile(t, "40_shadow.cont")
	if !strings.Contains(got, "ok:p") {
		t.Fatalf("got %q", got)
	}
}

func TestLipgloss(t *testing.T) {
	got := runFile(t, "42_lipgloss.cont")
	if !strings.Contains(got, "contin") || !strings.Contains(got, "CPS") {
		t.Fatalf("got %q", got)
	}
}

func TestFibers(t *testing.T) {
	got := runFile(t, "15_fibers.cont")
	if !strings.Contains(got, "fiber-a") || !strings.Contains(got, "ok") {
		t.Fatalf("got %q", got)
	}
}

func TestFiles(t *testing.T) {
	got := runFile(t, "16_files.cont")
	if !strings.Contains(got, "hello files") || !strings.Contains(got, "removed") {
		t.Fatalf("got %q", got)
	}
}

func TestIntroHello(t *testing.T) {
	got := runFile(t, "01_hello.cont")
	if strings.TrimSpace(got) != "hello, contin" {
		t.Fatalf("got %q", got)
	}
}

func TestIntroFact(t *testing.T) {
	got := runFile(t, "08_recursion.cont")
	if strings.TrimSpace(got) != "120" {
		t.Fatalf("got %q", got)
	}
}

func TestWhileLib(t *testing.T) {
	got := runFile(t, "13_while.cont")
	if !strings.Contains(got, "stop") {
		t.Fatalf("got %q", got)
	}
}

func TestAutodiff(t *testing.T) {
	got := runFile(t, "26_autodiff.cont")
	if strings.TrimSpace(got) != "11 7" {
		t.Fatalf("got %q", got)
	}
}

func TestGradientDescent(t *testing.T) {
	got := runFile(t, "27_gradient_descent.cont")
	if !strings.Contains(got, "2.99") {
		t.Fatalf("got %q", got)
	}
}

func TestBacktrackingQueens(t *testing.T) {
	got := runFile(t, "28_backtracking.cont")
	if strings.TrimSpace(got) != "[1, 3, 0, 2]" {
		t.Fatalf("got %q", got)
	}
}

func TestFFILibs(t *testing.T) {
	got := runFile(t, "41_ffi_libs.cont")
	if !strings.Contains(got, "lease released") {
		t.Fatalf("got %q", got)
	}
}

func TestNestedArrowRun(t *testing.T) {
	got := run(t, `
let add = x => y => x + y;
let add2 = await add(2);
let n = await add2(3);
print(n, halt);
`)
	if strings.TrimSpace(got) != "5" {
		t.Fatalf("got %q", got)
	}
}

func TestChainedEqRun(t *testing.T) {
	got := run(t, `
let a = 1;
let b = 1;
let c = 1;
if (a === b && b === c) {
    print("yes", halt);
} else {
    print("no", halt);
}
`)
	if strings.TrimSpace(got) != "yes" {
		t.Fatalf("got %q", got)
	}
}

func TestDeepRecursion(t *testing.T) {
	src := `
function down(n, k) {
    if(n <= 0, function() { k(n); }, function() { down(n - 1, k); });
}
down(5000, function(r) {
    print(r, halt);
});
`
	got := run(t, src)
	if strings.TrimSpace(got) != "0" {
		t.Fatalf("got %q", got)
	}
}

func TestShortCircuitAnd(t *testing.T) {
	got := run(t, `
if(false && missing, function() { print("t", halt); }, function() { print("f", halt); });
`)
	if strings.TrimSpace(got) != "f" {
		t.Fatalf("got %q", got)
	}
}

func TestShortCircuitOr(t *testing.T) {
	got := run(t, `
if(true || missing, function() { print("t", halt); }, function() { print("f", halt); });
`)
	if strings.TrimSpace(got) != "t" {
		t.Fatalf("got %q", got)
	}
}

func TestAssignUndefined(t *testing.T) {
	prog, err := parser.Parse(`nope = 1; print(nope, halt);`)
	if err != nil {
		t.Fatal(err)
	}
	prog = desugar.Program(prog)
	vm := interp.New()
	lib.Install(vm)
	if err := vm.Run(prog); err == nil {
		t.Fatal("expected undefined assign error")
	}
}

func TestFieldAssign(t *testing.T) {
	got := run(t, `
var o = { a: 1 };
o.a = 2;
print(o.a, halt);
`)
	if strings.TrimSpace(got) != "2" {
		t.Fatalf("got %q", got)
	}
}

func TestIndexAssign(t *testing.T) {
	got := run(t, `
var xs = [1, 2];
xs[0] = 9;
xs[2] = 3;
print(xs[0], xs[2], halt);
`)
	if strings.TrimSpace(got) != "9 3" {
		t.Fatalf("got %q", got)
	}
}

func TestIfSpliceNamed(t *testing.T) {
	got := run(t, `
var seen = 0;
function yes(k) {
    seen = 1;
    k();
}
if(true, yes, function() {});
print(seen, halt);
`)
	if strings.TrimSpace(got) != "1" {
		t.Fatalf("got %q", got)
	}
}
