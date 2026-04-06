package internal

import (
	"fmt"
	"strings"
	"sync"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
)

// PlaceholderType represents the type of a DSL placeholder.
type PlaceholderType int

const (
	PlaceholderExpr     PlaceholderType = iota // %e
	PlaceholderStmt                            // %s
	PlaceholderWildcard                        // %_
)

// Placeholder represents a placeholder found in a pattern string.
type Placeholder struct {
	Type  PlaceholderType
	Index int    // index in the original pattern string's placeholder list
	Stub  string // the generated stub name (e.g., __tsqr_0)
}

// PatternAST is a parsed pattern with placeholder metadata.
type PatternAST struct {
	SourceFile   *ast.SourceFile
	Root         *ast.Node // the root node to match against (first statement's expression, etc.)
	RootKind     ast.Kind
	Placeholders []Placeholder
	// Maps stub names to placeholder indices
	StubMap map[string]int
}

var patternCache sync.Map // map[string]*PatternAST

// ParsePattern parses a pattern string and returns a PatternAST.
// Results are cached globally by pattern string.
func ParsePattern(pattern string) (*PatternAST, error) {
	if cached, ok := patternCache.Load(pattern); ok {
		return cached.(*PatternAST), nil
	}

	result, err := parsePatternUncached(pattern)
	if err != nil {
		return nil, err
	}

	patternCache.Store(pattern, result)
	return result, nil
}

func parsePatternUncached(pattern string) (*PatternAST, error) {
	preprocessed, placeholders := preprocess(pattern)

	opts := ast.SourceFileParseOptions{
		FileName: "/pattern.ts",
	}
	sf := parser.ParseSourceFile(opts, preprocessed, core.ScriptKindTSX)
	ast.SetParentInChildren(sf.AsNode())

	if sf.Statements == nil || len(sf.Statements.Nodes) == 0 {
		return nil, fmt.Errorf("pattern %q produced no statements", pattern)
	}

	// Build stub map
	stubMap := make(map[string]int)
	for i, p := range placeholders {
		stubMap[p.Stub] = i
	}

	// Extract the root node — unwrap ExpressionStatement if needed
	root := sf.Statements.Nodes[0]
	if root.Kind == ast.KindExpressionStatement {
		root = root.AsExpressionStatement().Expression
	}

	return &PatternAST{
		SourceFile:   sf,
		Root:         root,
		RootKind:     root.Kind,
		Placeholders: placeholders,
		StubMap:      stubMap,
	}, nil
}

// preprocess replaces %e, %s, %_ with syntactically valid stubs.
func preprocess(pattern string) (string, []Placeholder) {
	var result strings.Builder
	var placeholders []Placeholder
	stubIndex := 0

	i := 0
	for i < len(pattern) {
		if i+1 < len(pattern) && pattern[i] == '%' {
			switch pattern[i+1] {
			case 'e':
				stub := fmt.Sprintf("__tsqr_%d", stubIndex)
				placeholders = append(placeholders, Placeholder{
					Type:  PlaceholderExpr,
					Index: stubIndex,
					Stub:  stub,
				})
				result.WriteString(stub)
				stubIndex++
				i += 2
				continue
			case 's':
				stub := fmt.Sprintf("__tsqr_%d", stubIndex)
				placeholders = append(placeholders, Placeholder{
					Type:  PlaceholderStmt,
					Index: stubIndex,
					Stub:  stub + ";",
				})
				result.WriteString(stub + ";")
				stubIndex++
				i += 2
				continue
			case '_':
				stub := fmt.Sprintf("__tsqr_%d", stubIndex)
				placeholders = append(placeholders, Placeholder{
					Type:  PlaceholderWildcard,
					Index: stubIndex,
					Stub:  stub,
				})
				result.WriteString(stub)
				stubIndex++
				i += 2
				continue
			}
		}
		result.WriteByte(pattern[i])
		i++
	}

	return result.String(), placeholders
}

// IsPlaceholderNode checks if a node is a placeholder stub identifier.
// Returns the placeholder index and true if it is, or -1 and false if not.
func (p *PatternAST) IsPlaceholderNode(node *ast.Node) (int, bool) {
	if node == nil {
		return -1, false
	}
	if node.Kind == ast.KindIdentifier {
		name := node.Text()
		if idx, ok := p.StubMap[name]; ok {
			return idx, true
		}
	}
	// Check for statement placeholders (ExpressionStatement wrapping the identifier)
	if node.Kind == ast.KindExpressionStatement {
		expr := node.AsExpressionStatement().Expression
		if expr.Kind == ast.KindIdentifier {
			name := expr.Text()
			if idx, ok := p.StubMap[name]; ok {
				if p.Placeholders[idx].Type == PlaceholderStmt {
					return idx, true
				}
			}
		}
	}
	return -1, false
}

// PlaceholderMatcherIndex returns the matcher index for a placeholder,
// accounting for wildcards being skipped in positional assignment.
func (p *PatternAST) PlaceholderMatcherIndex(placeholderIdx int) int {
	matcherIdx := 0
	for i := 0; i < placeholderIdx; i++ {
		if p.Placeholders[i].Type != PlaceholderWildcard {
			matcherIdx++
		}
	}
	return matcherIdx
}
