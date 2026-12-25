package tsqr

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/ast/host"
)

// Expression precedence, low to high. Only the order matters.
const (
	precAssign      = 1
	precConditional = 2
	precCoalesce    = 3
	precOr          = 4
	precBitOr       = 6
	precRelational  = 10
	precAdd         = 12
	precExponent    = 14
	precUnary       = 15
	precPostfix     = 16
	precChain       = 17 // optional chains, numbers and `new X` without arguments
	precCall        = 18
	precMember      = 19
	precPrimary     = 20
	precAlways      = 21 // a slot that always needs parentheses
)

var binaryPrec = map[ast.Kind]int{
	ast.KindCommaToken: 0, ast.KindQuestionQuestionToken: precCoalesce, ast.KindBarBarToken: precOr,
	ast.KindAmpersandAmpersandToken: 5, ast.KindBarToken: precBitOr, ast.KindCaretToken: 7, ast.KindAmpersandToken: 8,
	ast.KindEqualsEqualsToken: 9, ast.KindExclamationEqualsToken: 9,
	ast.KindEqualsEqualsEqualsToken: 9, ast.KindExclamationEqualsEqualsToken: 9,
	ast.KindLessThanLessThanToken: 11, ast.KindGreaterThanGreaterThanToken: 11, ast.KindGreaterThanGreaterThanGreaterThanToken: 11,
	ast.KindPlusToken: precAdd, ast.KindMinusToken: precAdd,
	ast.KindAsteriskToken: 13, ast.KindSlashToken: 13, ast.KindPercentToken: 13,
	ast.KindAsteriskAsteriskToken: precExponent,
}

func operatorPrec(k ast.Kind) int {
	if host.Assignment(k) {
		return precAssign
	}
	if p, ok := binaryPrec[k]; ok {
		return p
	}
	return precRelational // < > <= >= in instanceof
}

// precedence is how tightly n binds, so a slot can decide on parentheses.
func precedence(n *ast.Node) int {
	switch n.Kind {
	case ast.KindSpreadElement:
		return 0
	case ast.KindArrowFunction, ast.KindYieldExpression:
		return precAssign
	case ast.KindConditionalExpression:
		return precConditional
	case ast.KindBinaryExpression:
		return operatorPrec(n.AsBinaryExpression().OperatorToken.Kind)
	case ast.KindAsExpression, ast.KindSatisfiesExpression:
		return precRelational
	case ast.KindPrefixUnaryExpression, ast.KindTypeOfExpression, ast.KindVoidExpression,
		ast.KindDeleteExpression, ast.KindAwaitExpression, ast.KindTypeAssertionExpression:
		return precUnary
	case ast.KindPostfixUnaryExpression:
		return precPostfix
	case ast.KindNumericLiteral:
		return precChain
	case ast.KindNewExpression:
		if n.AsNewExpression().Arguments == nil {
			return precChain
		}
		return precCall
	}
	if inChain(n) {
		return precChain
	}
	switch n.Kind {
	case ast.KindCallExpression, ast.KindTaggedTemplateExpression:
		return precCall
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindNonNullExpression:
		return precMember
	}
	return precPrimary
}

// inChain reports whether evaluating n can short-circuit an optional chain.
func inChain(n *ast.Node) bool {
	for {
		switch n.Kind {
		case ast.KindCallExpression:
			v := n.AsCallExpression()
			if v.QuestionDotToken != nil {
				return true
			}
			n = v.Expression
		case ast.KindPropertyAccessExpression:
			v := n.AsPropertyAccessExpression()
			if v.QuestionDotToken != nil {
				return true
			}
			n = v.Expression
		case ast.KindElementAccessExpression:
			v := n.AsElementAccessExpression()
			if v.QuestionDotToken != nil {
				return true
			}
			n = v.Expression
		case ast.KindNonNullExpression:
			n = n.AsNonNullExpression().Expression
		default:
			return false
		}
	}
}

// A hole is one capture occurrence in pattern or template text.
type hole struct {
	Span
	name string
	rest bool // $$$name
	id   bool // property name position: only an identifier fits
	min  int  // lowest precedence that fits without parentheses
}

// A word is an identifier the text means literally: a reference that an import
// can bind, or a name written with doubled dollars.
type word struct {
	Span
	name    string
	ref     bool
	escaped bool
}

// A shape is parsed pattern or template text and its holes in source order.
type shape struct {
	text  string
	root  *ast.Node
	holes []hole
	words []word
	prec  int
}

var dollarName = regexp.MustCompile(`^(\$+)([A-Za-z_]\w*)$`)
var interpolated = regexp.MustCompile("`[^`]*\\$\\{[^}]*\\$[A-Za-z_]")

// holeName splits $name and $$$name.
func holeName(text string) (name string, rest, ok bool) {
	if v := dollarName.FindStringSubmatch(text); v != nil && (len(v[1]) == 1 || len(v[1]) == 3) {
		return v[2], len(v[1]) == 3, true
	}
	return "", false, false
}

// unescape reads $$name as the identifier $name, and $$$$name as $$name.
func unescape(text string) string {
	if v := dollarName.FindStringSubmatch(text); v != nil && len(v[1])%2 == 0 {
		return text[len(v[1])/2:]
	}
	return text
}

func holeOf(n *ast.Node) (name string, rest, ok bool) {
	if n.Kind == ast.KindIdentifier {
		return holeName(n.Text())
	}
	return "", false, false
}

func compile(text string) (*shape, error) {
	// Parenthesized so that an object literal parses as an expression.
	f := Parse("/pattern.ts", "("+text+"\n)")
	statements := f.Statements.Nodes
	if len(f.Diagnostics()) > 0 || len(statements) != 1 || statements[0].Kind != ast.KindExpressionStatement {
		return nil, fmt.Errorf("%q is not a single expression", text)
	}
	outer := statements[0].AsExpressionStatement().Expression
	if outer.Kind != ast.KindParenthesizedExpression {
		return nil, fmt.Errorf("%q is not a single expression", text)
	}
	s := &shape{text: text, root: outer.AsParenthesizedExpression().Expression}
	s.prec = precedence(s.root)
	s.visit(s.root, 0)
	declared := 0
	host.References(outer, func(n *ast.Node, ref bool) {
		if v := dollarName.FindStringSubmatch(n.Text()); v != nil && len(v[1])%2 != 0 {
			declared++
			return
		}
		at, name := Span{n.End() - 1 - len(n.Text()), n.End() - 1}, unescape(n.Text())
		if escaped := name != n.Text(); escaped || ref {
			s.words = append(s.words, word{at, name, ref, escaped})
		}
	})
	if declared != len(s.holes) || interpolated.MatchString(text) {
		return nil, fmt.Errorf("%q has a capture in an unsupported position", text)
	}
	return s, nil
}

func (s *shape) hole(n *ast.Node, min int, list, id bool) bool {
	name, rest, ok := holeOf(n)
	if !ok || rest && !list {
		return false // an unsupported list capture is caught by the count in compile
	}
	s.holes = append(s.holes, hole{Span{n.End() - 1 - len(n.Text()), n.End() - 1}, name, rest, id, min})
	return true
}

func (s *shape) list(nodes []*ast.Node) {
	for _, n := range nodes {
		if !s.hole(n, precAssign, true, false) {
			s.visit(n, precAssign)
		}
	}
}

// visit records holes along with the precedence each surrounding slot needs.
func (s *shape) visit(n *ast.Node, min int) {
	if s.hole(n, min, false, false) {
		return
	}
	switch n.Kind {
	case ast.KindParenthesizedExpression:
		s.visit(n.AsParenthesizedExpression().Expression, 0)
	case ast.KindPropertyAccessExpression:
		v := n.AsPropertyAccessExpression()
		s.visit(v.Expression, precCall)
		s.hole(v.Name(), 0, false, true)
	case ast.KindElementAccessExpression:
		v := n.AsElementAccessExpression()
		s.visit(v.Expression, precCall)
		s.visit(v.ArgumentExpression, 0)
	case ast.KindCallExpression:
		v := n.AsCallExpression()
		s.visit(v.Expression, precCall)
		s.list(v.Arguments.Nodes)
	case ast.KindNewExpression:
		v := n.AsNewExpression()
		s.visit(v.Expression, precPrimary)
		if v.Arguments != nil {
			s.list(v.Arguments.Nodes)
		}
	case ast.KindSpreadElement:
		s.visit(n.AsSpreadElement().Expression, precAssign)
	case ast.KindBinaryExpression:
		v := n.AsBinaryExpression()
		op := v.OperatorToken.Kind
		left, right := operatorPrec(op), operatorPrec(op)+1
		switch {
		case host.Assignment(op):
			left, right = precPostfix, precAssign
		case op == ast.KindAsteriskAsteriskToken:
			left, right = precPostfix, precExponent
		case op == ast.KindQuestionQuestionToken: // cannot mix with || or &&
			left, right = precBitOr, precBitOr
		}
		s.visit(v.Left, left)
		s.visit(v.Right, right)
	case ast.KindPrefixUnaryExpression:
		s.visit(n.AsPrefixUnaryExpression().Operand, precUnary)
	case ast.KindTypeOfExpression, ast.KindVoidExpression, ast.KindDeleteExpression, ast.KindAwaitExpression:
		s.visit(n.Expression(), precUnary)
	case ast.KindNonNullExpression:
		s.visit(n.Expression(), precCall)
	case ast.KindConditionalExpression:
		v := n.AsConditionalExpression()
		s.visit(v.Condition, precCoalesce)
		s.visit(v.WhenTrue, precAssign)
		s.visit(v.WhenFalse, precAssign)
	case ast.KindArrayLiteralExpression:
		s.list(n.AsArrayLiteralExpression().Elements.Nodes)
	case ast.KindObjectLiteralExpression:
		for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
			switch p.Kind {
			case ast.KindPropertyAssignment:
				s.hole(p.Name(), 0, false, true)
				s.visit(p.AsPropertyAssignment().Initializer, precAssign)
			case ast.KindSpreadAssignment:
				s.visit(p.Expression(), precAssign)
			}
		}
	case ast.KindArrowFunction:
		s.visit(n.AsArrowFunction().Body, precAlways)
	}
}

var everyOp = [opCount]bool{true, true, true, true, true}

// CompiledPattern is an immutable structural matcher.
type CompiledPattern struct {
	includeTypeArguments bool
	shape                *shape
	op                   Op
	name                 string
	where                []func(*Match) bool
	// imports are the names that stand for exports instead of globals.
	imports map[string]Export
}

// compilePattern parses an expression with $name captures. $_ matches without
// capturing. $$$name captures the remaining arguments of a call.
func compilePattern(text string) (CompiledPattern, error) {
	s, err := compile(text)
	if err != nil {
		return CompiledPattern{}, err
	}
	site, ok := describe(s.root, everyOp)
	if !ok {
		return CompiledPattern{}, fmt.Errorf("%q must be a call, new, assignment, binary or member expression", text)
	}
	if err := supported(s.root); err != nil {
		return CompiledPattern{}, fmt.Errorf("%q: %w", text, err)
	}
	seen := map[string]bool{"_": false}
	for _, h := range s.holes {
		if seen[h.name] {
			return CompiledPattern{}, fmt.Errorf("%q captures $%s twice", text, h.name)
		}
		seen[h.name] = h.name != "_"
	}
	p := CompiledPattern{shape: s, op: site.Op, name: site.Name}
	if site.Key != nil && !site.Computed {
		if _, _, hole := holeOf(site.Key); hole {
			p.name = ""
		} else {
			p.name = unescape(site.Name)
		}
	}
	return p, nil
}

// IncludingTypeArguments also matches calls and constructors with explicit
// type arguments at the pattern root. The type arguments are not captured.
func (p CompiledPattern) IncludingTypeArguments() CompiledPattern {
	p.includeTypeArguments = true
	return p
}

// Import matches references to the specified exports under any local alias.
func (p CompiledPattern) Import(refs ...Export) CompiledPattern {
	p.imports = p.shape.bind(p.imports, refs)
	if site, _ := describe(p.shape.root, everyOp); site.Receiver == nil && site.Key != nil {
		if _, ok := p.imports[unescape(site.Name)]; ok {
			p.name = "" // the source may use another local name
		}
	}
	return p
}

func (s *shape) bind(old map[string]Export, refs []Export) map[string]Export {
	out := maps.Clone(old)
	if out == nil {
		out = map[string]Export{}
	}
	for _, x := range refs {
		x.validate()
		if !slices.ContainsFunc(s.words, func(w word) bool { return w.ref && w.name == x.local }) {
			panic(fmt.Sprintf("tsqr: %q does not use the imported name %s", s.text, x.local))
		}
		out[x.local] = x
	}
	return out
}

// Pattern parses a structural matcher. Invalid patterns panic at registration.
func Pattern(text string) CompiledPattern {
	p, err := compilePattern(text)
	if err != nil {
		panic("tsqr: " + err.Error())
	}
	return p
}

// Where adds a condition on a capture. It panics on an undeclared name, so a
// typo surfaces when the rule is registered.
func (p CompiledPattern) Where(name string, pred Matcher) CompiledPattern {
	declared := false
	for _, h := range p.shape.holes {
		declared = declared || h.name == name && name != "_"
	}
	if !declared {
		panic("tsqr: no capture named " + name)
	}
	p.where = append(p.where[:len(p.where):len(p.where)], func(m *Match) bool {
		for _, n := range m.Nodes(name) {
			if !pred.Test(m, n) {
				return false
			}
		}
		return true
	})
	return p
}

// AssignableTo accepts a union of globals and module exports.
func AssignableTo(types ...Export) Predicate {
	names := make([]host.TypeRef, len(types))
	for i, x := range types {
		names[i] = host.TypeRef{Module: x.module, Name: x.name}
	}
	return func(m *Match, n *ast.Node) bool {
		evidence := host.RelationTo(m.Checker, n, names...)
		if evidence == host.Unknown {
			m.Skip()
		}
		return evidence == host.Typed
	}
}

// supported mirrors match, so an unsupported construct fails registration
// instead of silently never matching.
func supported(p *ast.Node) error {
	each := func(nodes ...*ast.Node) error {
		for _, n := range nodes {
			if err := supported(n); err != nil {
				return err
			}
		}
		return nil
	}
	arguments := func(callee *ast.Node, types *ast.NodeList, list []*ast.Node) error {
		if types != nil {
			return errors.New("type arguments are not supported in patterns")
		}
		for i, a := range list {
			if _, rest, _ := holeOf(a); rest && i != len(list)-1 {
				return errors.New("a list capture must be the last argument")
			}
		}
		return errors.Join(supported(callee), each(list...))
	}
	switch p = strip(p); p.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindNumericLiteral,
		ast.KindBigIntLiteral, ast.KindRegularExpressionLiteral, ast.KindTrueKeyword, ast.KindFalseKeyword,
		ast.KindNullKeyword, ast.KindThisKeyword, ast.KindSuperKeyword:
		return nil
	case ast.KindPropertyAccessExpression:
		return supported(p.AsPropertyAccessExpression().Expression)
	case ast.KindElementAccessExpression:
		v := p.AsElementAccessExpression()
		return each(v.Expression, v.ArgumentExpression)
	case ast.KindCallExpression:
		v := p.AsCallExpression()
		return arguments(v.Expression, v.TypeArguments, v.Arguments.Nodes)
	case ast.KindNewExpression:
		v := p.AsNewExpression()
		if v.Arguments == nil {
			return arguments(v.Expression, v.TypeArguments, nil)
		}
		return arguments(v.Expression, v.TypeArguments, v.Arguments.Nodes)
	case ast.KindBinaryExpression:
		v := p.AsBinaryExpression()
		if v.OperatorToken.Kind != ast.KindCommaToken {
			return each(v.Left, v.Right)
		}
	case ast.KindPrefixUnaryExpression:
		return supported(p.AsPrefixUnaryExpression().Operand)
	case ast.KindTypeOfExpression, ast.KindVoidExpression, ast.KindDeleteExpression, ast.KindAwaitExpression:
		return supported(p.Expression())
	}
	return errors.New("unsupported syntax in a pattern")
}

func (m *Match) bind(name string, nodes []*ast.Node, rest bool) bool {
	if name != "_" {
		m.captures = append(m.captures, binding{name, nodes, rest})
	}
	return true
}

// match compares pattern p against source node n. Parentheses in the source
// are transparent except where a capture takes them. Optional calls must be explicit.
func (m *Match) match(p, n *ast.Node) bool {
	if name, _, ok := holeOf(p); ok {
		return n.Kind != ast.KindSpreadElement && m.bind(name, []*ast.Node{n}, false)
	}
	p, n = strip(p), strip(n)
	if p.Kind == ast.KindIdentifier {
		if x, ok := m.pattern.imports[unescape(p.Text())]; ok {
			return m.refers(n, x)
		}
	}
	if Literal(p) {
		return Literal(n) && p.Text() == n.Text()
	}
	if p.Kind != n.Kind {
		return false
	}
	switch p.Kind {
	case ast.KindIdentifier:
		return unescape(p.Text()) == n.Text()
	case ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindRegularExpressionLiteral:
		source := "(" + m.pattern.shape.text
		return source[host.Start(source, p.Pos()):p.End()] == m.Text(n)
	case ast.KindPropertyAccessExpression:
		a, b := p.AsPropertyAccessExpression(), n.AsPropertyAccessExpression()
		if (a.QuestionDotToken == nil) != (b.QuestionDotToken == nil) || a.Name().Kind != b.Name().Kind {
			return false
		}
		if name, _, ok := holeOf(a.Name()); ok {
			return m.match(a.Expression, b.Expression) && m.bind(name, []*ast.Node{b.Name()}, false)
		}
		return unescape(a.Name().Text()) == b.Name().Text() && m.match(a.Expression, b.Expression)
	case ast.KindElementAccessExpression:
		a, b := p.AsElementAccessExpression(), n.AsElementAccessExpression()
		return (a.QuestionDotToken == nil) == (b.QuestionDotToken == nil) &&
			m.match(a.Expression, b.Expression) && m.match(a.ArgumentExpression, b.ArgumentExpression)
	case ast.KindCallExpression:
		a, b := p.AsCallExpression(), n.AsCallExpression()
		return (a.QuestionDotToken == nil) == (b.QuestionDotToken == nil) && (b.TypeArguments == nil || m.pattern.includeTypeArguments && p == m.pattern.shape.root) &&
			m.match(a.Expression, b.Expression) && m.matchArguments(a.Arguments, b.Arguments)
	case ast.KindNewExpression:
		a, b := p.AsNewExpression(), n.AsNewExpression()
		return (b.TypeArguments == nil || m.pattern.includeTypeArguments && p == m.pattern.shape.root) && m.match(a.Expression, b.Expression) && m.matchArguments(a.Arguments, b.Arguments)
	case ast.KindBinaryExpression:
		a, b := p.AsBinaryExpression(), n.AsBinaryExpression()
		return a.OperatorToken.Kind == b.OperatorToken.Kind && m.match(a.Left, b.Left) && m.match(a.Right, b.Right)
	case ast.KindPrefixUnaryExpression:
		a, b := p.AsPrefixUnaryExpression(), n.AsPrefixUnaryExpression()
		return a.Operator == b.Operator && m.match(a.Operand, b.Operand)
	case ast.KindTypeOfExpression, ast.KindVoidExpression, ast.KindDeleteExpression, ast.KindAwaitExpression:
		return m.match(p.Expression(), n.Expression())
	}
	return true // keywords: equal kinds are equal
}

func (m *Match) matchArguments(p, n *ast.NodeList) bool {
	var want, got []*ast.Node
	if p != nil {
		want = p.Nodes
	}
	if n != nil {
		got = n.Nodes
	}
	for i, w := range want {
		if name, rest, _ := holeOf(w); rest {
			return m.bind(name, got[i:], true)
		}
		if i >= len(got) || !m.match(w, got[i]) {
			return false
		}
	}
	return len(want) == len(got)
}
