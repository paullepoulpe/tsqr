package tsqr

import (
	"fmt"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr/internal"
)

// patternMatcher implements TopLevelMatcher using the pattern DSL.
type patternMatcher struct {
	pat      *internal.PatternAST
	matchers []Matcher
}

// Pattern parses a TS/JS pattern string with placeholders and returns a TopLevelMatcher.
// Each %e/%s placeholder must have a corresponding Matcher passed positionally.
// %_ placeholders are wildcards that match any expression and are skipped in positional assignment.
func Pattern(pattern string, matchers ...Matcher) TopLevelMatcher {
	pat, err := internal.ParsePattern(pattern)
	if err != nil {
		panic(fmt.Sprintf("tsqr.Pattern: %v", err))
	}

	// Count non-wildcard placeholders
	expected := 0
	for _, p := range pat.Placeholders {
		if p.Type != internal.PlaceholderWildcard {
			expected++
		}
	}
	if len(matchers) != expected {
		panic(fmt.Sprintf("tsqr.Pattern: expected %d matchers, got %d", expected, len(matchers)))
	}

	return &patternMatcher{
		pat:      pat,
		matchers: matchers,
	}
}

// Match performs structural comparison of the candidate node against the pattern.
func (p *patternMatcher) Match(ctx *MatchContext, node *ast.Node) bool {
	return p.matchNode(ctx, p.pat.Root, node)
}

func (p *patternMatcher) matchNode(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	if patNode == nil && candNode == nil {
		return true
	}
	if patNode == nil || candNode == nil {
		return false
	}

	// Check if pattern node is a placeholder
	if idx, ok := p.pat.IsPlaceholderNode(patNode); ok {
		ph := p.pat.Placeholders[idx]
		if ph.Type == internal.PlaceholderWildcard {
			return true
		}
		matcherIdx := p.pat.PlaceholderMatcherIndex(idx)
		return p.matchers[matcherIdx].Match(ctx, candNode)
	}

	// Non-placeholder: kinds must match
	if patNode.Kind != candNode.Kind {
		return false
	}

	// Compare based on node kind
	switch patNode.Kind {
	case ast.KindIdentifier:
		return patNode.Text() == candNode.Text()

	case ast.KindStringLiteral:
		return patNode.Text() == candNode.Text()

	case ast.KindNumericLiteral:
		return patNode.Text() == candNode.Text()

	case ast.KindCallExpression:
		return p.matchCallExpression(ctx, patNode, candNode)

	case ast.KindPropertyAccessExpression:
		return p.matchPropertyAccess(ctx, patNode, candNode)

	case ast.KindBinaryExpression:
		return p.matchBinaryExpression(ctx, patNode, candNode)

	case ast.KindExpressionStatement:
		return p.matchNode(ctx,
			patNode.AsExpressionStatement().Expression,
			candNode.AsExpressionStatement().Expression)

	case ast.KindVariableStatement:
		return p.matchVariableStatement(ctx, patNode, candNode)

	case ast.KindBlock:
		return p.matchBlock(ctx, patNode, candNode)

	case ast.KindIfStatement:
		return p.matchIfStatement(ctx, patNode, candNode)

	case ast.KindReturnStatement:
		return p.matchReturnStatement(ctx, patNode, candNode)

	case ast.KindArrowFunction:
		return p.matchArrowFunction(ctx, patNode, candNode)

	case ast.KindParenthesizedExpression:
		return p.matchNode(ctx,
			patNode.AsParenthesizedExpression().Expression,
			candNode.AsParenthesizedExpression().Expression)

	case ast.KindPrefixUnaryExpression:
		patPre := patNode.AsPrefixUnaryExpression()
		candPre := candNode.AsPrefixUnaryExpression()
		return patPre.Operator == candPre.Operator &&
			p.matchNode(ctx, patPre.Operand, candPre.Operand)

	case ast.KindAwaitExpression:
		return p.matchNode(ctx,
			patNode.AsAwaitExpression().Expression,
			candNode.AsAwaitExpression().Expression)

	case ast.KindNewExpression:
		return p.matchNewExpression(ctx, patNode, candNode)

	case ast.KindArrayLiteralExpression:
		return p.matchNodeList(ctx,
			patNode.AsArrayLiteralExpression().Elements,
			candNode.AsArrayLiteralExpression().Elements)

	case ast.KindSpreadElement:
		return p.matchNode(ctx,
			patNode.AsSpreadElement().Expression,
			candNode.AsSpreadElement().Expression)

	case ast.KindTemplateExpression:
		return p.matchTemplateExpression(ctx, patNode, candNode)

	case ast.KindElementAccessExpression:
		patElem := patNode.AsElementAccessExpression()
		candElem := candNode.AsElementAccessExpression()
		return p.matchNode(ctx, patElem.Expression, candElem.Expression) &&
			p.matchNode(ctx, patElem.ArgumentExpression, candElem.ArgumentExpression)

	case ast.KindConditionalExpression:
		patCond := patNode.AsConditionalExpression()
		candCond := candNode.AsConditionalExpression()
		return p.matchNode(ctx, patCond.Condition, candCond.Condition) &&
			p.matchNode(ctx, patCond.WhenTrue, candCond.WhenTrue) &&
			p.matchNode(ctx, patCond.WhenFalse, candCond.WhenFalse)

	case ast.KindAsExpression:
		patAs := patNode.AsAsExpression()
		candAs := candNode.AsAsExpression()
		return p.matchNode(ctx, patAs.Expression, candAs.Expression)

	// Tokens and keywords match by kind alone
	case ast.KindTrueKeyword, ast.KindFalseKeyword,
		ast.KindNullKeyword, ast.KindThisKeyword,
		ast.KindSuperKeyword, ast.KindVoidKeyword:
		return true

	default:
		// For unhandled kinds, try generic child matching
		return p.matchChildrenGeneric(ctx, patNode, candNode)
	}
}

func (p *patternMatcher) matchCallExpression(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patCall := patNode.AsCallExpression()
	candCall := candNode.AsCallExpression()

	if !p.matchNode(ctx, patCall.Expression, candCall.Expression) {
		return false
	}

	return p.matchNodeList(ctx, patCall.Arguments, candCall.Arguments)
}

func (p *patternMatcher) matchNewExpression(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patNew := patNode.AsNewExpression()
	candNew := candNode.AsNewExpression()

	if !p.matchNode(ctx, patNew.Expression, candNew.Expression) {
		return false
	}

	return p.matchNodeList(ctx, patNew.Arguments, candNew.Arguments)
}

func (p *patternMatcher) matchPropertyAccess(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patProp := patNode.AsPropertyAccessExpression()
	candProp := candNode.AsPropertyAccessExpression()

	return p.matchNode(ctx, patProp.Expression, candProp.Expression) &&
		p.matchNode(ctx, patProp.Name(), candProp.Name())
}

func (p *patternMatcher) matchBinaryExpression(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patBin := patNode.AsBinaryExpression()
	candBin := candNode.AsBinaryExpression()

	return patBin.OperatorToken.Kind == candBin.OperatorToken.Kind &&
		p.matchNode(ctx, patBin.Left, candBin.Left) &&
		p.matchNode(ctx, patBin.Right, candBin.Right)
}

func (p *patternMatcher) matchVariableStatement(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patVS := patNode.AsVariableStatement()
	candVS := candNode.AsVariableStatement()
	patDeclList := patVS.DeclarationList.AsVariableDeclarationList()
	candDeclList := candVS.DeclarationList.AsVariableDeclarationList()

	if len(patDeclList.Declarations.Nodes) != len(candDeclList.Declarations.Nodes) {
		return false
	}
	for i, patDecl := range patDeclList.Declarations.Nodes {
		candDecl := candDeclList.Declarations.Nodes[i]
		if !p.matchNode(ctx, patDecl, candDecl) {
			return false
		}
	}
	return true
}

func (p *patternMatcher) matchBlock(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patBlock := patNode.AsBlock()
	candBlock := candNode.AsBlock()

	if patBlock.Statements == nil && candBlock.Statements == nil {
		return true
	}
	if patBlock.Statements == nil || candBlock.Statements == nil {
		return false
	}

	return p.matchStatementList(ctx, patBlock.Statements.Nodes, candBlock.Statements.Nodes)
}

func (p *patternMatcher) matchIfStatement(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patIf := patNode.AsIfStatement()
	candIf := candNode.AsIfStatement()

	if !p.matchNode(ctx, patIf.Expression, candIf.Expression) {
		return false
	}
	if !p.matchNode(ctx, patIf.ThenStatement, candIf.ThenStatement) {
		return false
	}
	return p.matchNode(ctx, patIf.ElseStatement, candIf.ElseStatement)
}

func (p *patternMatcher) matchReturnStatement(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patRet := patNode.AsReturnStatement()
	candRet := candNode.AsReturnStatement()
	return p.matchNode(ctx, patRet.Expression, candRet.Expression)
}

func (p *patternMatcher) matchArrowFunction(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patArrow := patNode.AsArrowFunction()
	candArrow := candNode.AsArrowFunction()

	// Match parameters
	if patArrow.Parameters != nil && candArrow.Parameters != nil {
		if !p.matchNodeList(ctx, patArrow.Parameters, candArrow.Parameters) {
			return false
		}
	}
	// Match body
	return p.matchNode(ctx, patArrow.Body, candArrow.Body)
}

func (p *patternMatcher) matchTemplateExpression(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	patTmpl := patNode.AsTemplateExpression()
	candTmpl := candNode.AsTemplateExpression()

	if !p.matchNode(ctx, patTmpl.Head, candTmpl.Head) {
		return false
	}

	if patTmpl.TemplateSpans == nil && candTmpl.TemplateSpans == nil {
		return true
	}
	if patTmpl.TemplateSpans == nil || candTmpl.TemplateSpans == nil {
		return false
	}

	return p.matchNodeList(ctx, patTmpl.TemplateSpans, candTmpl.TemplateSpans)
}

func (p *patternMatcher) matchNodeList(ctx *MatchContext, patList, candList *ast.NodeList) bool {
	if patList == nil && candList == nil {
		return true
	}
	if patList == nil || candList == nil {
		return false
	}

	patNodes := patList.Nodes
	candNodes := candList.Nodes

	// Check for variadic last matcher
	if len(patNodes) > 0 {
		lastPatIdx, isPlaceholder := p.pat.IsPlaceholderNode(patNodes[len(patNodes)-1])
		if isPlaceholder && p.pat.Placeholders[lastPatIdx].Type != internal.PlaceholderWildcard {
			matcherIdx := p.pat.PlaceholderMatcherIndex(lastPatIdx)
			if matcherIdx < len(p.matchers) {
				if vm, ok := p.matchers[matcherIdx].(VariadicMatcher); ok {
					// Match all non-variadic elements first
					if len(candNodes) < len(patNodes)-1 {
						return false
					}
					for i := 0; i < len(patNodes)-1; i++ {
						if !p.matchNode(ctx, patNodes[i], candNodes[i]) {
							return false
						}
					}
					// Pass remaining candidates to variadic matcher
					return vm.MatchVariadic(ctx, candNodes[len(patNodes)-1:])
				}
			}
		}
	}

	// Non-variadic: exact length match
	if len(patNodes) != len(candNodes) {
		return false
	}

	for i := range patNodes {
		if !p.matchNode(ctx, patNodes[i], candNodes[i]) {
			return false
		}
	}
	return true
}

func (p *patternMatcher) matchStatementList(ctx *MatchContext, patStmts, candStmts []*ast.Node) bool {
	if len(patStmts) != len(candStmts) {
		return false
	}
	for i := range patStmts {
		if !p.matchNode(ctx, patStmts[i], candStmts[i]) {
			return false
		}
	}
	return true
}

func (p *patternMatcher) matchChildrenGeneric(ctx *MatchContext, patNode, candNode *ast.Node) bool {
	var patChildren []*ast.Node
	var candChildren []*ast.Node

	patNode.ForEachChild(func(child *ast.Node) bool {
		patChildren = append(patChildren, child)
		return false
	})
	candNode.ForEachChild(func(child *ast.Node) bool {
		candChildren = append(candChildren, child)
		return false
	})

	if len(patChildren) != len(candChildren) {
		return false
	}

	for i := range patChildren {
		if !p.matchNode(ctx, patChildren[i], candChildren[i]) {
			return false
		}
	}
	return true
}

// Kinds returns the root node kind of the parsed pattern.
func (p *patternMatcher) Kinds(ctx *MatchContext) []ast.Kind {
	return []ast.Kind{p.pat.RootKind}
}

// PendingQuery delegates to child matchers that implement Searchable.
func (p *patternMatcher) PendingQuery() PendingQuery {
	for _, m := range p.matchers {
		if s, ok := m.(Searchable); ok {
			return s.PendingQuery()
		}
	}
	return &noopQuery{}
}

// noopQuery is a placeholder query that matches all files.
type noopQuery struct{}

func (q *noopQuery) Merge(other PendingQuery) {}
func (q *noopQuery) Execute() ([]string, error) {
	return nil, nil
}
