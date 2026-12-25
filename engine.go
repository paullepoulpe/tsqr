// Package tsqr finds and rewrites JavaScript and TypeScript expressions using the TypeScript compiler.
//
// Handlers receive real tsgo nodes. A rule is registered either with a
// structural Pattern (On, Rewrite) or with At, which visits every call,
// construction or write of one name whatever its exact syntax.
package tsqr

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/ast/host"
)

// Op is the kind of expression at the root of a match.
type Op uint8

const (
	Call Op = iota
	New
	Write
	Binary
	Member
	opCount
)

// Site describes a candidate expression. Name is the called, constructed,
// written or read identifier, with literal bracket access normalized.
type Site struct {
	Op                  Op
	Name                string
	Root, Receiver, Key *ast.Node
	Value               *ast.Node
	Args                []*ast.Node
	Simple, Computed    bool
}

type binding struct {
	name  string
	nodes []*ast.Node
	rest  bool
}

// Match is valid only during the handler call it is passed to.
type Match struct {
	rule  string
	order int
	Site
	Source   string
	Checker  *host.Checker // nil in syntax-only runs
	unit     *unit
	pattern  *CompiledPattern
	captures []binding
}

// unit is the state of one file's scan.
type unit struct {
	file     *ast.SourceFile
	module   bool
	imports  []host.Source // once surveyed
	surveyed bool
	result   Result
}

// A Suggestion is a change that needs review before it is applied.
type Suggestion struct {
	Title string `json:"title"`
	// Preferred marks the one to take when several are offered.
	Preferred bool  `json:"preferred,omitempty"`
	Edits     Patch `json:"edits"`
}

type Finding struct {
	order int
	Span
	Rule       string `json:"rule"`
	Confidence string `json:"confidence"`
	Help       string `json:"help,omitempty"`
	// Withheld explains why a requested rewrite produced no fix.
	Withheld    string       `json:"withheld,omitempty"`
	Fix         Patch        `json:"fix,omitempty"`
	Suggestions []Suggestion `json:"suggestions,omitempty"`
}

// Accepted returns the edits to make when suggestions are allowed: the fix, or
// else the only or the one preferred suggestion.
func (f *Finding) Accepted() Patch {
	if f.Fix != nil || len(f.Suggestions) == 0 {
		return f.Fix
	}
	if len(f.Suggestions) == 1 {
		return f.Suggestions[0].Edits
	}
	var chosen Patch
	for _, s := range f.Suggestions {
		if s.Preferred {
			if chosen != nil {
				return nil
			}
			chosen = s.Edits
		}
	}
	return chosen
}

// Result is what one file produced. Skipped counts candidates that a rule
// declined to report because it lacked the type evidence it requires.
type Result struct {
	Findings []Finding `json:"findings"`
	Skipped  int       `json:"skipped"`
}

func (m *Match) Span(n *ast.Node) Span {
	return Span{host.Start(m.Source, n.Pos()), n.End()}
}

func (m *Match) Text(n *ast.Node) string {
	s := m.Span(n)
	return m.Source[s.Start:s.End]
}

// Node returns a single capture. It panics on an undeclared name.
func (m *Match) Node(name string) *ast.Node { return m.Nodes(name)[0] }

// Nodes returns every node bound to a capture, including list captures.
func (m *Match) Nodes(name string) []*ast.Node {
	if b := m.bound(name); b != nil {
		return b.nodes
	}
	var names []string
	for _, b := range m.captures {
		names = append(names, b.name)
	}
	panic("tsqr: " + m.rule + ": no capture named " + name + ", available captures: " + strings.Join(names, ", "))
}

func (m *Match) bound(name string) *binding {
	for i := range m.captures {
		if m.captures[i].name == name {
			return &m.captures[i]
		}
	}
	return nil
}

// Binding says where a name comes from. It works without types.
func (m *Match) Binding(n *ast.Node) host.Binding { return host.Resolve(m.unit.file, strip(n)) }

// Lookup says what a name would mean where n is.
func (m *Match) Lookup(n *ast.Node, name string) host.Binding {
	return host.Lookup(m.unit.file, n, name)
}

// Global reports whether an identifier is the global of that name.
func (m *Match) Global(n *ast.Node) host.Evidence { return host.Global(m.unit.file, m.Checker, n) }

func (m *Match) Report(help string) *Finding {
	return m.ReportAt(m.Root, help)
}

// ReportAt anchors a diagnostic to a specific node, independently of its fix.
func (m *Match) ReportAt(node *ast.Node, help string) *Finding {
	f := Finding{Span: m.Span(node), order: m.order, Rule: m.rule, Confidence: "syntax", Help: help}
	r := &m.unit.result
	r.Findings = append(r.Findings, f)
	return &r.Findings[len(r.Findings)-1]
}

// Replace reports the match with a rendered template as its fix. When the
// rewrite cannot be done safely the finding says why and carries no fix.
func (m *Match) Replace(t CompiledTemplate) *Finding {
	f := m.Report("")
	edits, err := m.Render(t)
	if err != nil {
		f.Withheld = err.Error()
	}
	f.Fix = edits
	return f
}

// Skip records a candidate that needs type evidence this run does not have.
func (m *Match) Skip() { m.unit.result.Skipped++ }

type Handler func(*Match)

type registration struct {
	rule   string
	order  int
	handle Handler
}

type indexKey struct {
	op   Op
	name string
}

// Engine is immutable once scanning starts and safe for concurrent scans.
type Engine struct {
	rules map[indexKey][]registration
	ops   [opCount]bool
	next  int
}

// Rule groups handlers under a single diagnostic name.
type Rule struct {
	engine *Engine
	name   string
}

// Rule returns a registration scope. Handlers keep their name even if
// registrations for different rules are interleaved.
func (e *Engine) Rule(name string) Rule {
	if name == "" {
		panic("tsqr: empty rule name")
	}
	return Rule{e, name}
}

// At visits every op on name. An empty name visits all of them.
func (r Rule) At(op Op, name string, h Handler) {
	e := r.engine
	if e.rules == nil {
		e.rules = make(map[indexKey][]registration)
	}
	k := indexKey{op, name}
	e.rules[k] = append(e.rules[k], registration{r.name, e.next, h})
	e.next++
	e.ops[op] = true
}

func (r Rule) On(p CompiledPattern, h Handler) {
	r.At(p.op, p.name, func(m *Match) {
		if p.Match(m) {
			h(m)
		}
	})
}

// Match compares the pattern with the root of m and, on success, replaces the
// captures of m. A handler registered with At can use it to pick a template.
func (p CompiledPattern) Match(m *Match) bool {
	if m.Op != p.op || p.name != "" && m.Name != p.name {
		return false
	}
	trial := *m
	trial.pattern, trial.captures = &p, nil
	if !trial.match(p.shape.root, m.Root) {
		return false
	}
	for _, check := range p.where {
		if !check(&trial) {
			return false
		}
	}
	m.pattern, m.captures = trial.pattern, trial.captures
	return true
}

// Rewrite registers a template for every match. Unbound captures are rule errors.
func (r Rule) Rewrite(p CompiledPattern, t CompiledTemplate) {
	if err := t.check(&p); err != nil {
		panic("tsqr: " + err.Error())
	}
	r.On(p, func(m *Match) { m.Replace(t) })
}

func Parse(file, src string) *ast.SourceFile {
	return host.Parse(file, src)
}

// Scan visits f in source order. c may be nil for a syntax-only run.
func (e *Engine) Scan(f *ast.SourceFile, c *host.Checker) Result {
	u := &unit{file: f, module: host.IsModule(f), result: Result{Findings: []Finding{}}}
	source := f.Text()
	var walk func(*ast.Node) bool
	walk = func(n *ast.Node) bool {
		if s, ok := e.site(n); ok {
			e.run(e.rules[indexKey{s.Op, s.Name}], s, source, c, u)
			if s.Name != "" {
				e.run(e.rules[indexKey{s.Op, ""}], s, source, c, u)
			}
		}
		return n.ForEachChild(walk)
	}
	walk(f.AsNode())
	slices.SortStableFunc(u.result.Findings, func(a, b Finding) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		if a.End != b.End {
			return a.End - b.End
		}
		return a.order - b.order
	})
	return u.result
}

func (e *Engine) run(handlers []registration, s Site, source string, c *host.Checker, u *unit) {
	for _, h := range handlers {
		h.handle(&Match{rule: h.rule, order: h.order, Site: s, Source: source, Checker: c, unit: u})
	}
}

func (e *Engine) site(n *ast.Node) (Site, bool) { return describe(n, e.ops) }

// describe reads the operation at n if its kind is wanted.
func describe(n *ast.Node, wanted [opCount]bool) (s Site, ok bool) {
	var target *ast.Node
	switch n.Kind {
	case ast.KindCallExpression:
		v := n.AsCallExpression()
		s.Op, target, s.Args = Call, v.Expression, v.Arguments.Nodes
	case ast.KindNewExpression:
		v := n.AsNewExpression()
		s.Op, target = New, v.Expression
		if v.Arguments != nil {
			s.Args = v.Arguments.Nodes
		}
	case ast.KindBinaryExpression:
		v := n.AsBinaryExpression()
		if !host.Assignment(v.OperatorToken.Kind) {
			s.Op, s.Root = Binary, n
			return s, wanted[Binary]
		}
		s.Op, target, s.Value = Write, v.Left, v.Right
		s.Simple = v.OperatorToken.Kind == ast.KindEqualsToken
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		s.Op, target = Member, n
	default:
		return s, false
	}
	if !wanted[s.Op] {
		return s, false
	}
	s.Root = n
	switch target = strip(target); target.Kind {
	case ast.KindIdentifier:
		s.Key = target
		s.Name = target.Text()
	case ast.KindPropertyAccessExpression:
		p := target.AsPropertyAccessExpression()
		s.Receiver, s.Key = p.Expression, p.Name()
		if s.Key.Kind == ast.KindIdentifier {
			s.Name = s.Key.Text()
		}
	case ast.KindElementAccessExpression:
		p := target.AsElementAccessExpression()
		s.Receiver, s.Key, s.Computed = p.Expression, p.ArgumentExpression, true
		if Literal(s.Key) {
			s.Name = s.Key.Text()
		}
	}
	return s, true
}

func strip(n *ast.Node) *ast.Node {
	for n.Kind == ast.KindParenthesizedExpression {
		n = n.AsParenthesizedExpression().Expression
	}
	return n
}

// Literal reports whether n is a string with no interpolation.
func Literal(n *ast.Node) bool {
	return n != nil && (n.Kind == ast.KindStringLiteral || n.Kind == ast.KindNoSubstitutionTemplateLiteral)
}
