package tsqr

import (
	"fmt"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr/internal"
)

// templateReplacement implements Replacement using a TS/JS template with placeholders.
type templateReplacement struct {
	pat          *internal.PatternAST
	replacements []Replacement
}

// Template creates a Replacement from a TS/JS template string with placeholders.
// Each %e/%s placeholder must have a corresponding Replacement passed positionally.
func Template(pattern string, replacements ...Replacement) Replacement {
	pat, err := internal.ParsePattern(pattern)
	if err != nil {
		panic(fmt.Sprintf("tsqr.Template: %v", err))
	}

	expected := 0
	for _, p := range pat.Placeholders {
		if p.Type != internal.PlaceholderWildcard {
			expected++
		}
	}
	if len(replacements) != expected {
		panic(fmt.Sprintf("tsqr.Template: expected %d replacements, got %d", expected, len(replacements)))
	}

	return &templateReplacement{
		pat:          pat,
		replacements: replacements,
	}
}

// Text generates the replacement code by substituting placeholders.
func (t *templateReplacement) Text(ctx *ReplacementContext) string {
	source := t.pat.SourceFile.Text()
	root := t.pat.Root

	var result strings.Builder
	t.emitNode(ctx, source, root, &result)
	return result.String()
}

func (t *templateReplacement) emitNode(ctx *ReplacementContext, source string, node *ast.Node, result *strings.Builder) {
	if node == nil {
		return
	}

	// Check if this node is a placeholder
	if idx, ok := t.pat.IsPlaceholderNode(node); ok {
		ph := t.pat.Placeholders[idx]
		if ph.Type == internal.PlaceholderWildcard {
			return
		}
		matcherIdx := t.pat.PlaceholderMatcherIndex(idx)
		result.WriteString(t.replacements[matcherIdx].Text(ctx))
		return
	}

	// For non-placeholder nodes, emit source text for leaf nodes
	// or recurse into children for composite nodes
	var children []*ast.Node
	node.ForEachChild(func(child *ast.Node) bool {
		children = append(children, child)
		return false
	})

	if len(children) == 0 {
		// Leaf node — emit its source text
		result.WriteString(source[node.Pos():node.End()])
		return
	}

	// Composite node — emit text between and around children
	pos := node.Pos()
	for _, child := range children {
		// Emit text between previous position and this child
		if child.Pos() > pos {
			result.WriteString(source[pos:child.Pos()])
		}
		t.emitNode(ctx, source, child, result)
		pos = child.End()
	}
	// Emit trailing text
	if pos < node.End() {
		result.WriteString(source[pos:node.End()])
	}
}
