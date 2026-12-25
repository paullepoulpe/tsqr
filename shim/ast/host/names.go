package host

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

type Origin uint8

const (
	Free     Origin = iota // declared by no code in the file
	Local                  // declared in the file
	Imported               // from Module, as its export Name
)

// Binding is where a name comes from, decided without types. Name is "default"
// for a default import and "*" for a namespace.
type Binding struct {
	Origin       Origin
	Module, Name string
}

// Resolve finds the binding of an identifier, or of `member` in `ns.member`
// when ns is a namespace import. Anything else counts as local. A `declare`
// statement describes a global, so it does not bind the name.
func Resolve(f *ast.SourceFile, n *ast.Node) Binding {
	if n.Kind == ast.KindPropertyAccessExpression {
		v := n.AsPropertyAccessExpression()
		if v.Expression.Kind == ast.KindIdentifier && v.Name().Kind == ast.KindIdentifier {
			if b := Resolve(f, v.Expression); b.Origin == Imported && b.Name == "*" {
				b.Name = v.Name().Text()
				return b
			}
		}
	}
	if n.Kind != ast.KindIdentifier {
		return Binding{Origin: Local}
	}
	return Lookup(f, n, n.Text())
}

// Lookup finds what a value name would mean at a node.
func Lookup(f *ast.SourceFile, at *ast.Node, name string) Binding {
	binder.BindSourceFile(f)
	const meaning = ast.SymbolFlagsValue | ast.SymbolFlagsAlias
	r := binder.NameResolver{CompilerOptions: &core.CompilerOptions{}}
	s := r.Resolve(at, name, meaning, nil, false, true)
	if s == nil && ast.IsGlobalSourceFile(f.AsNode()) {
		if top := f.AsNode().Locals().Get(name); top != nil && top.Flags()&meaning != 0 {
			s = top
		}
	}
	if s == nil {
		return Binding{}
	}
	declarations := s.Declarations()
	ambient := func(d *ast.Node) bool { return d.Flags&ast.NodeFlagsAmbient != 0 }
	if len(declarations) > 0 && !slices.ContainsFunc(declarations, func(d *ast.Node) bool { return !ambient(d) }) {
		return Binding{}
	}
	if s.Flags()&ast.SymbolFlagsAlias != 0 {
		for _, d := range declarations {
			if b, ok := imported(d); ok {
				return b
			}
		}
	}
	return Binding{Origin: Local}
}

func imported(d *ast.Node) (Binding, bool) {
	b := Binding{Origin: Imported}
	switch d.Kind {
	case ast.KindImportSpecifier:
		b.Name = exportedName(d)
	case ast.KindImportClause:
		b.Name = "default"
	case ast.KindNamespaceImport:
		b.Name = "*"
	case ast.KindImportEqualsDeclaration:
		m := d.AsImportEqualsDeclaration().ModuleReference
		if m.Kind != ast.KindExternalModuleReference {
			return b, false
		}
		b.Name, b.Module = "*", m.Expression().Text()
		return b, true
	default:
		return b, false
	}
	for d != nil && d.Kind != ast.KindImportDeclaration {
		d = d.Parent
	}
	if d == nil {
		return b, false
	}
	b.Module = d.AsImportDeclaration().ModuleSpecifier.Text()
	return b, true
}

func exportedName(specifier *ast.Node) string {
	if p := specifier.PropertyName(); p != nil {
		return p.Text()
	}
	return specifier.Name().Text()
}

// ImportName is one name an import declaration introduces.
type ImportName struct {
	Start, End  int
	Name, Local string
	Type        bool
}

// Import is one import declaration. Clause is negative without a clause, and
// Open is negative without braces.
type Import struct {
	Start, End          int
	Module              string
	ModuleStart         int
	Clause, Open, Close int
	Type, Attributes    bool
	Default, Namespace  *ImportName
	Named               []ImportName
}

// Names summarizes how a file uses names by text, which tells when a name is
// certainly available. Uses leaves out those of an imported name that an inner
// declaration hides, so it also tells when an import is unused.
type Names struct {
	Imports        []Import
	Uses, Decls    map[string]int
	JSX            bool
	Prologue, Body int // end of the directives, start of the first statement
}

// IsModule reports whether the file has an import or export statement.
func IsModule(f *ast.SourceFile) bool {
	return slices.ContainsFunc(f.Statements.Nodes, func(s *ast.Node) bool {
		switch s.Kind {
		case ast.KindImportDeclaration, ast.KindExportDeclaration, ast.KindExportAssignment:
			return true
		case ast.KindImportEqualsDeclaration:
			return s.AsImportEqualsDeclaration().ModuleReference.Kind == ast.KindExternalModuleReference
		}
		return ast.HasSyntacticModifier(s, ast.ModifierFlagsExport)
	})
}

// A Source is one imported name, with its Binding fields.
type Source struct {
	Binding
	Local string
}

// Sources lists the names a file imports with declarations.
func Sources(f *ast.SourceFile) (out []Source) {
	add := func(module *ast.Node, name string, local *ast.Node) {
		out = append(out, Source{Binding{Imported, module.Text(), name}, local.Text()})
	}
	for _, s := range f.Statements.Nodes {
		switch s.Kind {
		case ast.KindImportDeclaration:
			d := s.AsImportDeclaration()
			if d.ImportClause == nil {
				continue
			}
			if n := d.ImportClause.Name(); n != nil {
				add(d.ModuleSpecifier, "default", n)
			}
			if b := d.ImportClause.AsImportClause().NamedBindings; b == nil {
			} else if b.Kind == ast.KindNamespaceImport {
				add(d.ModuleSpecifier, "*", b.Name())
			} else {
				for _, e := range b.Elements() {
					add(d.ModuleSpecifier, exportedName(e), e.Name())
				}
			}
		case ast.KindImportEqualsDeclaration:
			if m := s.AsImportEqualsDeclaration().ModuleReference; m.Kind == ast.KindExternalModuleReference {
				add(m.Expression(), "*", s.Name())
			}
		}
	}
	return out
}

func Survey(f *ast.SourceFile) Names {
	src := f.Text()
	out := Names{Uses: map[string]int{}, Decls: map[string]int{}, Body: len(src)}
	directives := true
	for _, s := range f.Statements.Nodes {
		if directives && s.Kind == ast.KindExpressionStatement && s.Expression().Kind == ast.KindStringLiteral {
			out.Prologue = s.End()
			continue
		}
		if directives {
			out.Body = Start(src, s.Pos())
		}
		directives = false
		if s.Kind == ast.KindImportDeclaration {
			out.Imports = append(out.Imports, describe(src, s))
		}
	}
	var walk func(parent, n *ast.Node)
	walk = func(parent, n *ast.Node) {
		switch n.Kind {
		case ast.KindIdentifier:
			switch role(parent, n) {
			case use:
				out.Uses[n.Text()]++
			case declaration:
				out.Decls[n.Text()]++
			}
		case ast.KindJsxElement, ast.KindJsxSelfClosingElement, ast.KindJsxFragment:
			out.JSX = true
		case ast.KindExportDeclaration:
			if n.AsExportDeclaration().ModuleSpecifier != nil {
				return // names in another module
			}
		}
		n.ForEachChild(func(child *ast.Node) bool {
			walk(n, child)
			return false
		})
	}
	walk(nil, f.AsNode())
	out.discountHidden(f)
	return out
}

func (names Names) discountHidden(f *ast.SourceFile) {
	hidden := map[string]bool{}
	for _, d := range names.Imports {
		for _, n := range append([]*ImportName{d.Default, d.Namespace}, pointers(d.Named)...) {
			if n != nil && names.Decls[n.Local] > 1 {
				hidden[n.Local] = true
			}
		}
	}
	if len(hidden) == 0 {
		return
	}
	References(f.AsNode(), func(n *ast.Node, ref bool) {
		if ref && hidden[n.Text()] && isValue(n) && Lookup(f, n, n.Text()).Origin != Imported {
			names.Uses[n.Text()]--
		}
	})
}

// isValue reports whether a name can only mean a value. A type may refer to an
// import that a variable of the same name does not hide.
func isValue(n *ast.Node) bool {
	return n.Parent.Kind == ast.KindShorthandPropertyAssignment || ast.IsExpressionNode(n) && !ast.IsPartOfTypeQuery(n)
}

func pointers(names []ImportName) (out []*ImportName) {
	for i := range names {
		out = append(out, &names[i])
	}
	return out
}

func describe(src string, s *ast.Node) Import {
	d := s.AsImportDeclaration()
	name := func(n *ast.Node, export string, local *ast.Node, typeOnly bool) ImportName {
		return ImportName{Start(src, n.Pos()), n.End(), export, local.Text(), typeOnly}
	}
	out := Import{
		Start: Start(src, s.Pos()), End: s.End(), Module: d.ModuleSpecifier.Text(), ModuleStart: Start(src, d.ModuleSpecifier.Pos()),
		Clause: -1, Open: -1, Attributes: d.Attributes != nil,
	}
	if d.ImportClause == nil {
		return out
	}
	clause := d.ImportClause.AsImportClause()
	out.Clause = Start(src, d.ImportClause.Pos())
	// `import type` and `import defer` change what the names mean.
	out.Type = clause.PhaseModifier != ast.KindUnknown
	if n := d.ImportClause.Name(); n != nil {
		v := name(n, "default", n, false)
		out.Default = &v
	}
	if b := clause.NamedBindings; b != nil {
		if b.Kind == ast.KindNamespaceImport {
			v := name(b, "*", b.Name(), false)
			out.Namespace = &v
		} else {
			out.Open, out.Close = Start(src, b.Pos()), b.End()-1
			for _, e := range b.Elements() {
				out.Named = append(out.Named, name(e, exportedName(e), e.Name(), e.AsImportSpecifier().IsTypeOnly))
			}
		}
	}
	return out
}

type roleKind uint8

const (
	other roleKind = iota
	use
	declaration
)

// role tells a reference from a declared name, a property name or a label.
func role(parent, n *ast.Node) roleKind {
	named := parent.Name() == n
	switch parent.Kind {
	case ast.KindPropertyAccessExpression, ast.KindMetaProperty, ast.KindPropertyAssignment, ast.KindMethodDeclaration,
		ast.KindPropertyDeclaration, ast.KindPropertySignature, ast.KindMethodSignature, ast.KindGetAccessor,
		ast.KindSetAccessor, ast.KindEnumMember, ast.KindJsxAttribute, ast.KindNamedTupleMember, ast.KindImportAttribute:
		if named {
			return other
		}
	case ast.KindQualifiedName:
		if n == parent.AsQualifiedName().Right {
			return other
		}
	case ast.KindLabeledStatement, ast.KindBreakStatement, ast.KindContinueStatement, ast.KindJsxNamespacedName,
		ast.KindNamespaceExport, ast.KindNamespaceExportDeclaration:
		return other
	case ast.KindImportSpecifier, ast.KindBindingElement:
		if n == parent.PropertyName() {
			return other
		}
		if named {
			return declaration
		}
	case ast.KindExportSpecifier:
		if p := parent.PropertyName(); p != nil && n != p {
			return other
		}
	case ast.KindJsxOpeningElement, ast.KindJsxClosingElement, ast.KindJsxSelfClosingElement:
		if c := n.Text()[0]; c >= 'a' && c <= 'z' {
			return other
		}
	case ast.KindImportClause, ast.KindNamespaceImport, ast.KindImportEqualsDeclaration, ast.KindVariableDeclaration,
		ast.KindParameter, ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindClassDeclaration,
		ast.KindClassExpression, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration, ast.KindJSTypeAliasDeclaration,
		ast.KindEnumDeclaration, ast.KindModuleDeclaration, ast.KindTypeParameter:
		if named {
			return declaration
		}
	}
	return use
}

// References visits the identifiers under n and says which ones are uses.
func References(n *ast.Node, visit func(n *ast.Node, ref bool)) {
	n.ForEachChild(func(child *ast.Node) bool {
		if child.Kind == ast.KindIdentifier {
			visit(child, role(n, child) == use)
		}
		References(child, visit)
		return false
	})
}
