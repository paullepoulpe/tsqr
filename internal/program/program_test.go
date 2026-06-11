package program

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// TestTypedProgramResolvesDOM is the critical de-risk: it builds a real typed
// program, resolves the DOM `Element` type, and checks assignability against
// the static type of an expression — exercising the //go:linkname bridge to
// the unexported isTypeAssignableTo at runtime.
func TestTypedProgramResolvesDOM(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.ts")
	src := `
const el: HTMLDivElement = document.createElement("div");
const notEl: string = "hello";
el.innerHTML = "x";
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	prog := New(Options{RootDir: dir, Files: []string{file}})
	if prog == nil {
		t.Fatal("New returned nil — typed program could not be constructed")
	}
	defer prog.Close()

	sf := prog.SourceFile(file)
	if sf == nil {
		t.Fatalf("program does not include %s; included: %v", file, keys(prog.byPath))
	}

	chk := prog.Checker()
	if chk == nil {
		t.Fatal("nil checker")
	}

	// Resolve the global DOM `Element` type.
	sym := chk.ResolveName("Element", sf.AsNode(), ast.SymbolFlagsType, false)
	if sym == nil {
		t.Fatal("could not resolve DOM type `Element` — lib.dom.d.ts not loaded")
	}
	elementType := chk.GetDeclaredTypeOfSymbol(sym)
	if elementType == nil {
		t.Fatal("nil declared type for Element")
	}

	// Find the `el` and `notEl` identifiers in `el.innerHTML = ...` / decls and
	// check their static types against Element via the linkname'd bridge.
	var elType, notElType *checker.Type
	var walk func(n *ast.Node)
	walk = func(n *ast.Node) {
		if n == nil {
			return
		}
		if n.Kind == ast.KindIdentifier {
			switch n.Text() {
			case "el":
				if elType == nil {
					elType = chk.GetTypeAtLocation(n)
				}
			case "notEl":
				if notElType == nil {
					notElType = chk.GetTypeAtLocation(n)
				}
			}
		}
		n.ForEachChild(func(c *ast.Node) bool { walk(c); return false })
	}
	walk(sf.AsNode())

	if elType == nil || notElType == nil {
		t.Fatalf("could not get types: el=%v notEl=%v", elType, notElType)
	}

	// HTMLDivElement is assignable to Element; string is not.
	if !checker.IsTypeAssignableTo(chk, elType, elementType) {
		t.Error("expected HTMLDivElement to be assignable to Element")
	}
	if checker.IsTypeAssignableTo(chk, notElType, elementType) {
		t.Error("expected string NOT to be assignable to Element")
	}
}

func keys(m map[string]*ast.SourceFile) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}
