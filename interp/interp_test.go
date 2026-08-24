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
	src, err := os.ReadFile(filepath.Join("..", "examples", "pythagoras.cont"))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, string(src))
	if strings.TrimSpace(got) != "5" {
		t.Fatalf("got %q", got)
	}
}

func TestBind(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "examples", "bind.cont"))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, string(src))
	if strings.TrimSpace(got) != "5" {
		t.Fatalf("got %q", got)
	}
}

func TestFact(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "examples", "fact.cont"))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, string(src))
	if strings.TrimSpace(got) != "3628800" {
		t.Fatalf("got %q", got)
	}
}

func TestCallcc(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "examples", "callcc.cont"))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, string(src))
	if strings.TrimSpace(got) != "3" {
		t.Fatalf("got %q", got)
	}
}

func TestDivideElse(t *testing.T) {
	got := runFile(t, "divide.cont")
	if !strings.Contains(got, "Failed:") {
		t.Fatalf("got %q", got)
	}
}

func TestEffects(t *testing.T) {
	got := runFile(t, "effects.cont")
	if strings.TrimSpace(got) != "Ada [1, 2, 3]" {
		t.Fatalf("got %q", got)
	}
}

func TestChoice(t *testing.T) {
	got := runFile(t, "choice.cont")
	if strings.TrimSpace(got) != "1 6" {
		t.Fatalf("got %q", got)
	}
}

func TestJoin(t *testing.T) {
	got := runFile(t, "join.cont")
	if strings.TrimSpace(got) != "Ada dark" {
		t.Fatalf("got %q", got)
	}
}

func TestPipe(t *testing.T) {
	got := runFile(t, "pipe.cont")
	if strings.TrimSpace(got) != "saved:Ada" {
		t.Fatalf("got %q", got)
	}
}

func TestLabel(t *testing.T) {
	got := runFile(t, "label.cont")
	if strings.TrimSpace(got) != "escaped" {
		t.Fatalf("got %q", got)
	}
}

func TestUsing(t *testing.T) {
	got := runFile(t, "using.cont")
	if !strings.Contains(got, "hello from log.txt") || !strings.Contains(got, "closed") {
		t.Fatalf("got %q", got)
	}
}

func TestGenerator(t *testing.T) {
	got := runFile(t, "generator.cont")
	if strings.TrimSpace(got) != "0\n1\n2\ndone" {
		t.Fatalf("got %q", got)
	}
}

func TestMatch(t *testing.T) {
	got := runFile(t, "match.cont")
	if strings.TrimSpace(got) != "Ada" {
		t.Fatalf("got %q", got)
	}
}

func runFile(t *testing.T, name string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "examples", name))
	if err != nil {
		t.Fatal(err)
	}
	return run(t, string(src))
}

func TestSupervise(t *testing.T) {
	got := runFile(t, "supervise.cont")
	if !strings.Contains(got, "supervisor restart") || !strings.Contains(got, "healthy") {
		t.Fatalf("got %q", got)
	}
}

func TestStateMachine(t *testing.T) {
	got := runFile(t, "statemachine.cont")
	if !strings.Contains(got, "flee 10") {
		t.Fatalf("got %q", got)
	}
}

func TestDeliberate(t *testing.T) {
	got := runFile(t, "deliberate.cont")
	if strings.TrimSpace(got) != "42" {
		t.Fatalf("got %q", got)
	}
}

func TestBackpressure(t *testing.T) {
	got := runFile(t, "backpressure.cont")
	if !strings.Contains(got, "processed 1") || !strings.Contains(got, "processed 3") {
		t.Fatalf("got %q", got)
	}
}

func TestWatchdog(t *testing.T) {
	got := runFile(t, "watchdog.cont")
	if !strings.Contains(got, "deadlock-path") {
		t.Fatalf("got %q", got)
	}
}

func TestBorrowLib(t *testing.T) {
	got := runFile(t, "borrow.cont")
	if !strings.Contains(got, "16") {
		t.Fatalf("got %q", got)
	}
}

func TestShadowLib(t *testing.T) {
	got := runFile(t, "shadow.cont")
	if !strings.Contains(got, "ok:p") {
		t.Fatalf("got %q", got)
	}
}

func TestLipgloss(t *testing.T) {
	got := runFile(t, "lipgloss.cont")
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

func TestFFILibs(t *testing.T) {
	got := runFile(t, "ffi_libs.cont")
	if !strings.Contains(got, "lease released") {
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
