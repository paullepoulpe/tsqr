package safety_web_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/rules/safety_web"
	"github.com/paullepoulpe/tsqr/runner"
)

type capture struct {
	mu    sync.Mutex
	diags []tsqr.Diagnostic
}

func (c *capture) OnFileResult(r *runner.FileResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.diags = append(c.diags, r.Diagnostics...)
}

func runRules(t *testing.T, src string, typed bool, rules ...tsqr.RuleFunc) []tsqr.Diagnostic {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "a.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	col := &capture{}
	r := runner.Runner{Rules: rules, Collector: col}
	if err := r.Run(runner.RunOptions{Files: []string{path}, Typed: typed, RootDir: dir}); err != nil {
		t.Fatalf("run: %v", err)
	}
	return col.diags
}

// Types let the receiver check distinguish a real DOM sink from an unrelated
// object with the same method name, and drive high vs low confidence.
func TestTypedReceiverFiltering(t *testing.T) {
	// document is a DOM Document → fires, high confidence.
	d := runRules(t, `document.write("<b>hi</b>");`, true, safety_web.BanDocumentWriteCalls)
	if len(d) != 1 {
		t.Fatalf("document.write: want 1 diagnostic, got %d", len(d))
	}
	if d[0].LowConfidence {
		t.Errorf("document.write on a typed Document should be high confidence")
	}

	// A number receiver with a (type-invalid) .write call → filtered out by types.
	d = runRules(t, `const n: number = 5;
// @ts-ignore
n.write("x");`, true, safety_web.BanDocumentWriteCalls)
	if len(d) != 0 {
		t.Errorf("number.write should be filtered by the Document receiver check, got %d", len(d))
	}
}

// The same code reports low confidence when no types are available.
func TestUntypedIsLowConfidence(t *testing.T) {
	d := runRules(t, `document.write("x");`, false, safety_web.BanDocumentWriteCalls)
	if len(d) != 1 {
		t.Fatalf("want 1 diagnostic, got %d", len(d))
	}
	if !d[0].LowConfidence {
		t.Errorf("untyped document.write should be low confidence")
	}
}

// Optional chaining on the call reaches the same sink.
func TestOptionalChaining(t *testing.T) {
	d := runRules(t, `document?.write("x");`, true, safety_web.BanDocumentWriteCalls)
	if len(d) != 1 {
		t.Errorf("document?.write should match, got %d", len(d))
	}
}

// Compound assignment (+=) is a real innerHTML sink.
func TestCompoundAssignment(t *testing.T) {
	src := `declare const el: HTMLElement;
el.innerHTML += "<b>x</b>";`
	d := runRules(t, src, true, safety_web.BanElementInnerHTMLAssignments)
	if len(d) != 1 {
		t.Errorf("el.innerHTML += ... should match, got %d", len(d))
	}
}

// eval is high confidence and also catches window.eval, not obj.eval.
func TestGlobalRef(t *testing.T) {
	d := runRules(t, `eval("1"); window.eval("2");`, true, safety_web.BanEvalCalls)
	if len(d) != 2 {
		t.Errorf("eval and window.eval should both match, got %d", len(d))
	}
	for _, x := range d {
		if x.LowConfidence {
			t.Errorf("eval should be high confidence")
		}
	}

	d = runRules(t, `const obj = { eval(s: string) { return s; } };
obj.eval("3");`, true, safety_web.BanEvalCalls)
	if len(d) != 0 {
		t.Errorf("obj.eval should NOT match the global eval ban, got %d", len(d))
	}
}
