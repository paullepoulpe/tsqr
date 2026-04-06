package internal

import (
	"github.com/microsoft/typescript-go/shim/ast"
)

// ImportEntry represents a single imported symbol.
type ImportEntry struct {
	ModulePath string
	ExportName string
	LocalName  string
	LocalNode  *ast.Node
	Namespace  bool // true for "import * as X" style
}

// ImportMap maps local names to their import origins.
type ImportMap struct {
	Entries []ImportEntry
}

// ByLocalName looks up an import entry by its local name.
func (m *ImportMap) ByLocalName(name string) *ImportEntry {
	if m == nil {
		return nil
	}
	for i := range m.Entries {
		if m.Entries[i].LocalName == name {
			return &m.Entries[i]
		}
	}
	return nil
}

// BuildImportMap scans a source file's import declarations and builds an ImportMap.
func BuildImportMap(sf *ast.SourceFile) *ImportMap {
	if sf.Statements == nil {
		return &ImportMap{}
	}

	var entries []ImportEntry

	for _, stmt := range sf.Statements.Nodes {
		if stmt.Kind != ast.KindImportDeclaration {
			continue
		}

		imp := stmt.AsImportDeclaration()
		modulePath := imp.ModuleSpecifier.Text()

		if imp.ImportClause == nil {
			// Side-effect import: import "module"
			continue
		}

		clause := imp.ImportClause.AsImportClause()

		// Default import: import foo from "module"
		if clause.Name() != nil {
			entries = append(entries, ImportEntry{
				ModulePath: modulePath,
				ExportName: "default",
				LocalName:  clause.Name().Text(),
				LocalNode:  clause.Name(),
				Namespace:  false,
			})
		}

		if clause.NamedBindings == nil {
			continue
		}

		switch clause.NamedBindings.Kind {
		case ast.KindNamespaceImport:
			// import * as foo from "module"
			nsImport := clause.NamedBindings.AsNamespaceImport()
			entries = append(entries, ImportEntry{
				ModulePath: modulePath,
				ExportName: "*",
				LocalName:  nsImport.Name().Text(),
				LocalNode:  nsImport.Name(),
				Namespace:  true,
			})

		case ast.KindNamedImports:
			// import { a, b as c } from "module"
			named := clause.NamedBindings.AsNamedImports()
			if named.Elements == nil {
				continue
			}
			for _, elem := range named.Elements.Nodes {
				spec := elem.AsImportSpecifier()
				exportName := spec.Name().Text()
				localName := exportName
				if spec.PropertyName != nil {
					// import { exportName as localName }
					exportName = spec.PropertyName.Text()
					localName = spec.Name().Text()
				}
				entries = append(entries, ImportEntry{
					ModulePath: modulePath,
					ExportName: exportName,
					LocalName:  localName,
					LocalNode:  spec.Name(),
					Namespace:  false,
				})
			}
		}
	}

	return &ImportMap{Entries: entries}
}
