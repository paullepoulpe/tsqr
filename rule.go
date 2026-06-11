package tsqr

import (
	"github.com/microsoft/typescript-go/shim/ast"
)

// TypeRequirement declares how much a rule depends on type information.
type TypeRequirement int

const (
	// Never: rule runs everywhere; no typed program is set up on its behalf.
	Never TypeRequirement = iota
	// WhenAvailable: rule runs everywhere; gets full types on typed files and
	// degrades (reporting low confidence) on untyped files.
	WhenAvailable
	// Always: rule only runs on files covered by a typed program.
	Always
)

// Rule is the interface received by RuleFunc. It has two implementations:
// RulePlanner (planning phase) and RuleExecutor (per-file execution).
type Rule interface {
	On(m TopLevelMatcher, fn func(ctx *RuleContext))
	RequireTypes(req TypeRequirement)
	RequireExplicitFiles()
	SetName(name string)
	SetDescription(desc string)
}

// RuleFunc defines a rule. Called once during planning (with RulePlanner)
// and once per file (with RuleExecutor).
type RuleFunc func(r Rule)

// handler pairs a matcher with its callback and owning rule.
type handler struct {
	matcher  TopLevelMatcher
	callback func(ctx *RuleContext)
	ruleName string
}

// RulePlanner is used during the planning phase to collect matchers and metadata.
type RulePlanner struct {
	name          string
	description   string
	typeReq       TypeRequirement
	explicitFiles bool
	matchers      []TopLevelMatcher
}

func (p *RulePlanner) On(m TopLevelMatcher, fn func(ctx *RuleContext)) {
	p.matchers = append(p.matchers, m)
}

func (p *RulePlanner) RequireTypes(req TypeRequirement) {
	p.typeReq = req
}

func (p *RulePlanner) RequireExplicitFiles() {
	p.explicitFiles = true
}

func (p *RulePlanner) SetName(name string) {
	p.name = name
}

func (p *RulePlanner) SetDescription(desc string) {
	p.description = desc
}

// Name returns the rule name.
func (p *RulePlanner) Name() string { return p.name }

// TypeRequirement returns the rule's declared type requirement.
func (p *RulePlanner) TypeRequirement() TypeRequirement { return p.typeReq }

// NeedsTypes returns whether this rule benefits from a typed program.
func (p *RulePlanner) NeedsTypes() bool { return p.typeReq != Never }

// RequiresExplicitFiles reports whether the rule opted out of autosearch.
func (p *RulePlanner) RequiresExplicitFiles() bool { return p.explicitFiles }

// Matchers returns all collected TopLevelMatchers.
func (p *RulePlanner) Matchers() []TopLevelMatcher { return p.matchers }

// RuleExecutor is used during per-file execution.
type RuleExecutor struct {
	name        string
	description string
	typeReq     TypeRequirement
	ctx         *MatchContext
	handlers    map[ast.Kind][]handler
}

// NewRuleExecutor creates a RuleExecutor with a per-file context.
func NewRuleExecutor(ctx *MatchContext) *RuleExecutor {
	return &RuleExecutor{
		ctx:      ctx,
		handlers: make(map[ast.Kind][]handler),
	}
}

func (e *RuleExecutor) On(m TopLevelMatcher, fn func(ctx *RuleContext)) {
	// Always rules only run on typed files.
	if e.typeReq == Always && !e.ctx.HasFullTypes() {
		return
	}
	h := handler{matcher: m, callback: fn, ruleName: e.name}
	for _, kind := range m.Kinds(e.ctx) {
		e.handlers[kind] = append(e.handlers[kind], h)
	}
}

func (e *RuleExecutor) RequireTypes(req TypeRequirement) { e.typeReq = req }

func (e *RuleExecutor) RequireExplicitFiles() {}

func (e *RuleExecutor) SetName(name string) {
	e.name = name
}

func (e *RuleExecutor) SetDescription(desc string) {
	e.description = desc
}

// Handlers returns the kind-indexed handler map.
func (e *RuleExecutor) Handlers() map[ast.Kind][]Handler {
	result := make(map[ast.Kind][]Handler)
	for kind, hs := range e.handlers {
		for _, h := range hs {
			result[kind] = append(result[kind], Handler{h})
		}
	}
	return result
}

// Handler wraps an internal handler for external use.
type Handler struct {
	h handler
}

// Matcher returns the handler's matcher.
func (h Handler) Matcher() TopLevelMatcher { return h.h.matcher }

// Callback returns the handler's callback.
func (h Handler) Callback() func(ctx *RuleContext) { return h.h.callback }

// RuleName returns the handler's rule name.
func (h Handler) RuleName() string { return h.h.ruleName }
