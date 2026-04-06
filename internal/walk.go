package internal

import (
	"github.com/microsoft/typescript-go/shim/ast"
)

// WalkAST performs a depth-first walk of the AST, calling the visitor for each node.
func WalkAST(root *ast.Node, visit func(node *ast.Node)) {
	visit(root)
	root.ForEachChild(func(child *ast.Node) bool {
		WalkAST(child, visit)
		return false
	})
}
