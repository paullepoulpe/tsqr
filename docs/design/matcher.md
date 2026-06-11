# Matcher

## Core Interface

`Matcher` is the central abstraction in tsqr. Given a tsgo AST node, it returns whether the node matches.

```go
type Matcher interface {
    Match(ctx MatchContext, node *ast.Node) bool
}
```

`MatchContext` is an interface, passed by value, providing read-only per-file state needed during matching:

```go
type MatchContext interface {
    Imports() *ImportMap
    SourceFile() *ast.SourceFile
    TypeChecker() *checker.Checker // never nil; see rule.md — "Typed Rules"
}
```

`TypeChecker` is on the matching surface because type-aware matchers (e.g., safety-web's `CouldBe`) query types during `Match`. Like `RuleContext.TypeChecker()`, it returns the full program checker on typed files and the single-file isolated checker otherwise.

The same underlying struct also implements `ReplacementContext` (see [replacement.md](replacement.md)), but the interfaces keep the concerns separate.

Everything in tsqr that decides whether a piece of code "matches" implements this interface — from high-level structural patterns down to individual node constraints.

## Extended Interfaces

Two additional interfaces extend `Matcher` for specific purposes:

```go
type Indexable interface {
    Kinds(ctx MatchContext) []ast.Kind
}

type Searchable interface {
    PendingQuery() PendingQuery
}
```

- **Indexable** declares which AST `Kind`s the matcher can trigger on, enabling kind-indexed dispatch during the AST walk (see [rule.md](rule.md)).
- **Searchable** provides a `PendingQuery` for file discovery, enabling autosearch (see [file-scoping.md](file-scoping.md)).

These are separate concerns: `Indexable` is about *which nodes* to check within a file, `Searchable` is about *which files* to check.

### Name-keyed dispatch

`Kinds()` alone is a coarse filter. When many rules target identifiers — or property accesses named specific things — every `Identifier` or `PropertyAccessExpression` node triggers `Match` on every such rule. To narrow further, matchers can optionally expose the specific names they care about via two capability interfaces:

```go
type NamedIdentifier interface {
    IdentifierNames(ctx MatchContext) []string
}

type NamedPropertyAccess interface {
    PropertyAccessNames(ctx MatchContext) []string
}
```

- **NamedIdentifier** — a matcher that only fires on identifiers with specific names declares them here. The engine builds a `(KindIdentifier, name)` index and dispatches the matcher only when an identifier's text matches one of the declared names.
- **NamedPropertyAccess** — same shape, keyed on the property name of a `PropertyAccessExpression` (the `.foo` part).

Both are **capability interfaces** in the `io.Closer` / `http.Flusher` style: a matcher implements them only when it actually has a narrowing key. An interface-assertion is a meaningful signal — no empty-slice sentinel. Matchers that trigger on these kinds without a fixed name simply don't implement the interface and fall back to kind-only dispatch.

Scope is intentionally narrow — just these two kinds. `Identifier` and `PropertyAccessExpression` are the high-frequency nodes where name-keyed dispatch pays off most. Other kinds (string literals, binary operators, etc.) are deferred until there's a demonstrated need.

Examples:

| Matcher | Implements |
|---|---|
| `Import` of a named export (local name `log`) | `NamedIdentifier` returning `["log"]` |
| `Import` of a namespace export (export `log`) | `NamedPropertyAccess` returning `["log"]` |
| `Pattern("log")` | `NamedIdentifier` returning `["log"]` |
| `Pattern("%e.log")` | `NamedPropertyAccess` returning `["log"]` |
| `Pattern("console.log(%e)")` | neither (root is `CallExpression`) |

`MatchContext` is in the signature because matchers like `Import` resolve names through the per-file import map.

### TopLevelMatcher

`TopLevelMatcher` combines all three interfaces. It is the type required by `Rule.On()`:

```go
type TopLevelMatcher interface {
    Matcher
    Indexable
    Searchable
}
```

Only matchers registered directly with `On()` need to be `TopLevelMatcher`. Child matchers inside a `Pattern` only need to implement `Matcher`. This keeps the composable building block simple while ensuring top-level handlers participate in both kind-indexed dispatch and file scoping.

Built-in matchers like `Pattern` and `Import` implement `TopLevelMatcher`. Custom matchers used as children in a `Pattern` (via `%e`/`%s` placeholders) only need `Matcher`.

## Composition

Since `Matcher` is a simple interface, matchers compose naturally:

- **Pattern** is a `TopLevelMatcher` that parses a TS/JS pattern string and structurally matches it against a subtree. Placeholders within the pattern are themselves bound to child `Matcher`s.
- **Capture** is a `Matcher` that always returns true and stores the matched node.
- **User-defined matchers** implement `Matcher` for use as children, or `TopLevelMatcher` for use with `On()`.

## Built-in Matchers

### Capture

A struct that always matches and stores the matched node. Implements both `Matcher` and `Replacement` (see [replacement.md](replacement.md)) — it captures a node during matching and re-emits its subtree during reification.

```go
type Capture struct {
    Constraint Matcher    // optional: if set, node must also satisfy this matcher
    node       *ast.Node
}

func (c *Capture) Match(ctx MatchContext, node *ast.Node) bool {
    if c.Constraint != nil && !c.Constraint.Match(ctx, node) {
        return false
    }
    c.node = node
    return true
}

func (c *Capture) Node() *ast.Node {
    return c.node
}
```

The optional `Constraint` field covers the common pattern of "capture this node, but only if it satisfies an additional predicate" — for example, capturing a receiver expression only when its type could be a DOM `Element`. Without a `Constraint`, `Capture` matches unconditionally (the default behavior). The node is assigned only when the constraint passes — a constraint rejection leaves the capture unmodified. (A *structural* failure elsewhere in the enclosing pattern can still leave a tentative binding behind; see "Binding contract" below.)

Usage — the same `msg` object is used in both `Pattern` (matching) and `Template` (replacement):

```go
msg := &tsqr.Capture{}

r.On(tsqr.Pattern("oldLogger.log(%e)", msg), func(ctx *tsqr.RuleContext) {
    ctx.Report(ctx.Node(), "Use newLogger instead.")
    ctx.Apply(tsqr.Replace(ctx.Node(), tsqr.Template("newLogger.log(%e)", msg)))
})
```

Usage with a constraint — capture only receivers whose type could be an `Element`:

```go
receiver := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
r.On(tsqr.Pattern("%e.innerHTML = %_", receiver), ...)
```

See [safety-web.md](safety-web.md) for the `CouldBe` matcher and the conventions for type-aware safety-web rules.

#### Binding contract

`Capture` (and `CaptureVariadic`) bindings have a narrow validity window:

- A capture's stored node is **meaningful only inside a callback whose own matcher bound it** during the successful match that fired the callback. Matching is single-threaded per file and a handler's callback runs immediately after its matcher returns true, so the values a callback reads are exactly those bound by that match.
- Outside that window the stored node is **unspecified**. In particular, a pattern that matches partially and then fails structurally may leave tentative bindings behind; the engine does not roll them back.
- **Sharing a capture across `On()` registrations is allowed** — each successful match rebinds it — but a callback must not read a capture that its own pattern doesn't bind.
- **Repeated use of one capture within a single pattern is last-write-wins.** It does not express an equality constraint between the two positions (no back-references). Use a custom matcher for "these two subtrees must be equal".

### CaptureVariadic

A struct that captures the current position and all remaining siblings. Implements both `Matcher` (single-node capture) and `VariadicMatcher` (multi-node capture). When used as the last placeholder in a `Pattern`, the pattern calls `MatchVariadic` to consume all remaining siblings. See [pattern-dsl.md](pattern-dsl.md).

```go
type VariadicMatcher interface {
    MatchVariadic(ctx MatchContext, nodes []*ast.Node) bool
}

type CaptureVariadic struct {
    nodes []*ast.Node
}

// Matcher interface — captures a single node
func (c *CaptureVariadic) Match(ctx MatchContext, node *ast.Node) bool {
    c.nodes = []*ast.Node{node}
    return true
}

// VariadicMatcher interface — captures all remaining siblings
func (c *CaptureVariadic) MatchVariadic(ctx MatchContext, nodes []*ast.Node) bool {
    c.nodes = nodes
    return true
}

func (c *CaptureVariadic) Nodes() []*ast.Node {
    return c.nodes
}
```

### Pattern

Structural matcher using the pattern DSL. Each `%e`/`%s` placeholder delegates to a child `Matcher` (passed positionally). See [pattern-dsl.md](pattern-dsl.md).

`Pattern` implements `TopLevelMatcher`:
- `Match`: structural comparison of the parsed pattern against AST nodes
- `Kinds`: returns the root node kind of the parsed pattern (e.g., `[KindCallExpression]`)
- `PendingQuery`: delegates to child matchers — if any child is `Searchable`, uses its query

```go
msg := &tsqr.Capture{}

// Pattern is a TopLevelMatcher. Each %e/%s position takes a Matcher.
tsqr.Pattern("oldLogger.log(%e)", msg)
```

#### Pattern and name-keyed dispatch

`Pattern` conditionally implements `NamedIdentifier` or `NamedPropertyAccess` based on the parsed root. Rather than a single `Pattern` type returning `nil` from the methods when not applicable, the factory wraps a shared base `*pattern` in a thin outer type that carries the capability method — the type system reflects which kinds of narrowing the value supports.

```go
// Shared behaviour: Match, Kinds, PendingQuery, …
type pattern struct { /* ... */ }

// Adds NamedIdentifier for patterns whose root is a bare identifier.
type namedIdentPattern struct {
    *pattern
    name string
}
func (p *namedIdentPattern) IdentifierNames(ctx MatchContext) []string {
    return []string{p.name}
}

// Adds NamedPropertyAccess for patterns whose root is a PropertyAccessExpression
// with a literal property name.
type namedPropPattern struct {
    *pattern
    name string
}
func (p *namedPropPattern) PropertyAccessNames(ctx MatchContext) []string {
    return []string{p.name}
}

func Pattern(s string, ms ...Matcher) TopLevelMatcher {
    base := buildPattern(s, ms)
    switch {
    case base.root.Kind == ast.KindIdentifier:
        return &namedIdentPattern{pattern: base, name: base.root.Text()}
    case isLiteralPropAccess(base.root):
        return &namedPropPattern{pattern: base, name: propName(base.root)}
    default:
        return base
    }
}
```

Patterns whose root is neither kind (`CallExpression`, `BinaryExpression`, etc.) return the base `*pattern`, which implements neither capability interface and uses kind-only dispatch.

Since placeholder positions accept any `Matcher`, you can use custom matchers — not just `Capture`:

```go
// Custom matcher: only match string literals
isStringLiteral := tsqr.MatcherFunc(func(ctx tsqr.MatchContext, node *ast.Node) bool {
    return node.Kind == ast.KindStringLiteral
})

// Pattern where the argument must be a string literal
tsqr.Pattern("console.log(%e)", isStringLiteral)
```

### MatcherFunc

Convenience adapter for turning a function into a `Matcher` (like `http.HandlerFunc`). Can be used as a child matcher inside `Pattern`, but **not** directly with `On()` since it only implements `Matcher`, not `TopLevelMatcher`.

```go
type MatcherFunc func(ctx MatchContext, node *ast.Node) bool

func (f MatcherFunc) Match(ctx MatchContext, node *ast.Node) bool { return f(ctx, node) }
```

## Matcher in Rules

`Rule.On` takes a `TopLevelMatcher` and a callback:

```go
// Rule interface method
On(m TopLevelMatcher, fn func(ctx *RuleContext))
```

The rule engine walks the AST of each file. For each node, it looks up the node's `Kind` in the kind-indexed handler map (built from `Indexable.Kinds()`). For matching kinds, it calls `m.Match(ctx, node)`. When it returns true, the callback fires with a `RuleContext` bound to that node.

## User-Defined Matchers

Users can implement `Matcher` for logic that the pattern DSL can't express. When used as a child inside `Pattern`, only `Matcher` is needed:

```go
type noAwaitInLoop struct{}

func (noAwaitInLoop) Match(ctx tsqr.MatchContext, node *ast.Node) bool {
    if node.Kind != ast.KindAwaitExpression {
        return false
    }
    // Walk up to check if inside a loop
    for p := node.Parent; p != nil; p = p.Parent {
        switch p.Kind {
        case ast.KindForStatement, ast.KindWhileStatement, ast.KindForOfStatement:
            return true
        case ast.KindFunctionDeclaration, ast.KindArrowFunction:
            return false // stop at function boundary
        }
    }
    return false
}
```

To use a custom matcher directly with `On()`, it must implement `TopLevelMatcher` — providing `Kinds()` and `PendingQuery()` in addition to `Match()`.
