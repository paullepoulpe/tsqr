// Package scanner re-exports tsgo scanner helpers for trivia-aware positions.
package scanner

import (
	"github.com/microsoft/typescript-go/internal/ast"
	"github.com/microsoft/typescript-go/internal/scanner"
)

// GetTokenPosOfNode returns the position of a node's first real token,
// skipping leading trivia (whitespace and comments).
func GetTokenPosOfNode(node *ast.Node, sourceFile *ast.SourceFile, includeJSDoc bool) int {
	return scanner.GetTokenPosOfNode(node, sourceFile, includeJSDoc)
}

// SkipTrivia advances pos past whitespace and comments in text.
func SkipTrivia(text string, pos int) int {
	return scanner.SkipTrivia(text, pos)
}
