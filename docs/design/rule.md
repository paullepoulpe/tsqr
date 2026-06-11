# Rule

## Rule Interface

`Rule` is an interface that `RuleFunc` receives. It has two implementations — one for the planning phase and one for per-file execution:

```go
type Rule interface {
    On(m TopLevelMatcher, fn func(ctx *RuleContext))
    RequireTypes(req TypeRequirement)
    RequireExplicitFiles()
    SetName(name string)
    SetDescription(desc string)
}

type RuleFunc func(r Rule)
```

- **`RulePlanner`** — used during the planning phase (before files are known). Collects `TopLevelMatcher`s for their `PendingQuery`s and records metadata. Ignores callbacks.
- **`RuleExecutor`** — used during per-file execution. Has a file context, builds the kind-indexed handler map, and fires callbacks during the AST walk.

Both satisfy `Rule`, so the same `RuleFunc` works in both phases.

## Defining a Rule

A rule is defined as a function that receives a `Rule` and configures it:

```go
func MigrateLogger(r tsqr.Rule) {
    r.SetName("migrate-logger")
    r.SetDescription("Replace oldLogger with newLogger")

    msg := &tsqr.Capture{}

    r.On(tsqr.Pattern("oldLogger.log(%e)", msg), func(ctx *tsqr.RuleContext) {
        ctx.Report(
            ctx.Node(),
            "Use newLogger instead.",
            tsqr.Replace(ctx.Node(), tsqr.Template("newLogger.log(%e)", msg)),
        )
    })
}
```

## Typed Rules

Rules declare what they need from the type checker via `RequireTypes`. The argument picks one of three levels:

```go
type TypeRequirement int

const (
    Never         TypeRequirement = iota // default: rule runs everywhere, no typed program is set up on its behalf
    WhenAvailable                        // rule runs everywhere; gets real types on typed files, degraded checker on untyped
    Always                               // rule only runs on files in a typed program; skipped otherwise
)

// Rule interface method
RequireTypes(req TypeRequirement)
```

Example:

```go
func NoFloatingPromises(r tsqr.Rule) {
    r.SetName("no-floating-promises")
    r.SetDescription("Disallow unhandled promises")
    r.RequireTypes(tsqr.Always)
    r.RequireExplicitFiles() // Pattern("%e", ...) has no bounded query; see "File Requirements"

    expr := &tsqr.Capture{}

    r.On(tsqr.Pattern("%e", expr), func(ctx *tsqr.RuleContext) {
        typ := ctx.TypeChecker().GetTypeAtLocation(expr.Node())
        if isPromiseLike(typ) {
            ctx.Report(expr.Node(), "Promises must be awaited or returned.")
        }
    })
}
```

(Note: `Pattern("%e", expr)` has no narrowing information, so this rule declares `RequireExplicitFiles()` — it runs only with an explicit file list and is skipped in autosearch runs. See "File Requirements" below.)

### Runner behavior

`RequireTypes` is inspected during the planning phase. If **any** rule calls it with `WhenAvailable` or `Always`, the runner sets up a typed program (tsconfig discovery, lib files, cross-file module resolution). If every rule is `Never` (or doesn't call `RequireTypes`), no typed program is set up.

Per file, each rule is dispatched according to its declared requirement:

- `Never` — always runs. `ctx.TypeChecker()` returns a single-file isolated checker; most type queries return loose / `any`.
- `WhenAvailable` — always runs. `ctx.TypeChecker()` returns the full program checker when the file is typed, and a single-file isolated checker when it isn't. The rule is expected to degrade gracefully (e.g., via `ctx.HasFullTypes()`).
- `Always` — runs only on typed files. Skipped silently on untyped files.

`ctx.TypeChecker()` is never nil. This lets engine internals (scope resolution for import references, `EnsureImport` collision detection) rely on a checker uniformly without branching on rule configuration.

## File Requirements

Some rules cannot bound the set of files they apply to — their matchers contain no literal text or import to search for (e.g., "every expression, type-checked"). Such rules declare it:

```go
// Rule interface method
RequireExplicitFiles()
```

Like `RequireTypes`, the declaration is inspected during the planning phase. It separates intent from accident:

- **Explicit `Files` run** — no effect; the rule runs normally. Queries are never consulted in this mode.
- **Autosearch run, rule declared** — the rule is skipped for the entire run. The runner records the rule name in `RunMetrics.SkippedRules` and CLIs surface a one-line warning (see [runner.md](runner.md) — "Skipped explicit-files-only rules"). All other rules run normally.
- **Autosearch run, rule *not* declared but registering an unboundable matcher** — fatal planning-phase error: `rule "no-floating-promises": Pattern("%e") produces no bounded query; narrow the pattern or declare RequireExplicitFiles()`. An unboundable matcher is usually a mistake, so the error stays the default — the declaration is how an author says "not a mistake."

Skipping is all-or-nothing per rule. An unboundable handler cannot soundly run on autosearch-discovered files — they are a subset of the files where it might match, violating the soundness property in [file-scoping.md](file-scoping.md) — and partial execution of a rule's handlers would be harder to reason about than a whole-rule skip ("rule X ran or didn't" is the unit users, notices, and exemptions reason about). A rule mixing boundable and unboundable handlers that wants the boundable ones to participate in autosearch should split into two rules.

`RequireExplicitFiles` is orthogonal to `RequireTypes`: one constrains which *runs* the rule participates in, the other which *files* it fires on within a run.

## RuleContext

`RuleContext` is passed to `On()` callbacks. It provides access to the matched node, the source file, and methods for reporting diagnostics and registering replacements.

```go
type RuleContext struct { ... }

// Access
func (ctx *RuleContext) Node() *ast.Node
func (ctx *RuleContext) SourceFile() *ast.SourceFile
func (ctx *RuleContext) TypeChecker() *checker.Checker
func (ctx *RuleContext) HasFullTypes() bool

// Transformations — apply a Fix without emitting a diagnostic
func (ctx *RuleContext) Apply(fix Fix)

// Diagnostics — emit a diagnostic; optionally attach a canonical fix and/or suggestions
func (ctx *RuleContext) Report(node *ast.Node, message string, fix Fix, suggestions ...Suggestion)

// Low-confidence variant — same as Report, but the diagnostic is marked low
// confidence and cannot carry a canonical fix (suggestions only).
func (ctx *RuleContext) ReportLowConfidence(node *ast.Node, message string, suggestions ...Suggestion)

type Suggestion struct {
    Label string
    Fix   Fix
}
```

- **`Node()`** — the AST node that triggered the `On()` handler (i.e., the node matched by the `TopLevelMatcher`).
- **`SourceFile()`** — the full source file AST. Useful for reading surrounding context or getting the file path.
- **`TypeChecker()`** — always returns a checker. Full program checker when the file is in a typed program; single-file isolated checker otherwise. See "Typed Rules" above.
- **`HasFullTypes()`** — true when `TypeChecker()` is a full program checker for this file; false when it's an isolated single-file checker. Used by `WhenAvailable` rules to decide whether to run the type-dependent path or degrade.
- **`Apply(fix)`** — apply a `Fix` without emitting a diagnostic. Used by pure codemod rules.
- **`Report(node, message, fix, suggestions...)`** — emit a diagnostic anchored to `node`. Pass `nil` for `fix` if the diagnostic has no canonical fix. Suggestions are optional variadic alternatives, each labeled.
- **`ReportLowConfidence(node, message, suggestions...)`** — like `Report`, but the diagnostic carries **low confidence**: the rule fired without enough information to be sure, typically a type-aware rule running on a degraded checker (see `HasFullTypes()`). Low-confidence diagnostics render as warnings, can be filtered by consumers (`--ignore-low-confidence`), and **cannot carry a canonical fix** — a rewrite whose applicability can't be proven must not be auto-applied, so the signature only admits suggestions. Confidence is per-diagnostic, not per-rule: the same rule reports high confidence on typed files and low confidence on untyped ones.

`Fix` is an interface value constructed from free-standing factories (`tsqr.Replace`, `tsqr.InsertBefore`, `tsqr.InsertAfter`) and composed with `tsqr.Combine` or the `Fix.And` method; see [replacement.md](replacement.md). Constructing a `Fix` does nothing by itself — submission happens via `ctx.Apply(fix)` or the `fix` argument of `ctx.Report`.

The canonical fix is applied in `--fix` / apply mode. Suggestions are surfaced as LSP code actions only and not applied automatically. A single `Report` can carry both a canonical fix and multiple suggestions. Low-confidence diagnostics never carry a canonical fix — `ReportLowConfidence` doesn't accept one.

All node-accepting functions accept any node in the file — not just `ctx.Node()`. Edits can target captured child nodes just as naturally.

## Rule Metadata

| Field | Type | Description |
|---|---|---|
| `Name` | `string` | Identifier for the rule (e.g., `"migrate-logger"`) |
| `Description` | `string` | Human-readable description of what the rule does |

## On() Handlers

A rule registers one or more handlers via `r.On(matcher, callback)`:

```go
// Rule interface method
On(m TopLevelMatcher, fn func(ctx *RuleContext))
```

`On()` requires a `TopLevelMatcher` — a matcher that implements `Matcher`, `Indexable`, and `Searchable` (see [matcher.md](matcher.md)). This ensures every handler participates in both kind-indexed dispatch and autosearch file scoping.

`Kinds()` receives the per-file `MatchContext` so matchers can inspect file state (e.g., the import map) to narrow their kinds. The context is stored on the `RuleExecutor` (set by the runner before calling the `RuleFunc`) and passed to `Kinds()` internally by `On()`:

```go
func (r *RuleExecutor) On(m TopLevelMatcher, fn func(ctx *RuleContext)) {
    h := handler{matcher: m, callback: fn, rule: r}
    for _, kind := range m.Kinds(r.ctx) {
        // If the matcher also exposes a name-keyed capability for this kind,
        // register under (kind, name); otherwise register kind-only.
        switch kind {
        case ast.KindIdentifier:
            if ni, ok := m.(NamedIdentifier); ok {
                for _, n := range ni.IdentifierNames(r.ctx) {
                    r.handlersByName[nameKey{kind, n}] = append(r.handlersByName[nameKey{kind, n}], h)
                }
                continue
            }
        case ast.KindPropertyAccessExpression:
            if np, ok := m.(NamedPropertyAccess); ok {
                for _, n := range np.PropertyAccessNames(r.ctx) {
                    r.handlersByName[nameKey{kind, n}] = append(r.handlersByName[nameKey{kind, n}], h)
                }
                continue
            }
        }
        r.handlers[kind] = append(r.handlers[kind], h)
    }
}
```

The AST walk dispatches against both maps: for each node, look up handlers in `handlers[node.Kind]`, and — if the node is an Identifier or PropertyAccess — additionally look up `handlersByName[{node.Kind, nameOf(node)}]`. Handlers registered under a name key only fire for matching names; handlers registered kind-only fire for all nodes of that kind.

`Pattern` implements `Kinds()` by returning the root node kind of its parsed pattern AST (e.g., `Pattern("oldLogger.log(%e)", ...)` parses to a `CallExpression`, so `Kinds()` returns `[KindCallExpression]`). When the root is an Identifier or a PropertyAccess with a literal name, `Pattern` also implements `NamedIdentifier` / `NamedPropertyAccess` (see [matcher.md](matcher.md)) so the handler is registered under a name key.

`Import` implements `Kinds()` by inspecting the import map:
- If the module is imported as a named import → `[KindIdentifier]`, plus `NamedIdentifier` returning the local names.
- If the module is imported as a namespace → `[KindPropertyAccessExpression]`, plus `NamedPropertyAccess` returning the export name.
- If the module is not imported in this file → `[]` (no kinds, handler is never registered).

A single matcher can trigger on multiple kinds.

### Multiple handlers

A single rule can have multiple `On()` calls. All handlers are checked **independently** — order does not matter, and multiple handlers can fire on the same node.

```go
func MigrateLogging(r tsqr.Rule) {
    r.SetName("migrate-logging")
    r.SetDescription("Replace oldLogger calls with newLogger")

    msg := &tsqr.Capture{}

    r.On(tsqr.Pattern("oldLogger.log(%e)", msg), func(ctx *tsqr.RuleContext) {
        ctx.Apply(tsqr.Replace(ctx.Node(), tsqr.Template("newLogger.info(%e)", msg)))
    })

    r.On(tsqr.Pattern("oldLogger.warn(%e)", msg), func(ctx *tsqr.RuleContext) {
        ctx.Apply(tsqr.Replace(ctx.Node(), tsqr.Template("newLogger.warn(%e)", msg)))
    })
}
```

Sharing `msg` across both registrations is fine — each successful match rebinds it, and each callback reads only what its own pattern bound (see [matcher.md](matcher.md) — "Binding contract").

### Conflicting replacements

Conflicts are detected on the lowered `TextEdit`s, not on "same node": two fixes conflict iff their emitted character ranges overlap (see [replacement.md](replacement.md) — "Conflict detection"). Two handlers may target the same node and still compose — structural diffing anchors unchanged regions, so edits to disjoint parts of one node don't collide. When ranges genuinely overlap, the engine reports a conflict rather than silently picking a winner.

## Execution Model

Internally, the Rule builds a `map[ast.Kind][]handler` from the `On()` calls, using each matcher's `Kinds()`.

A single AST pass executes all of a Rule's handlers:

1. For each node, look up `node.Kind` in the map
2. Run only the matchers registered for that kind
3. For every matcher that returns true, fire the corresponding callback
4. Callbacks receive a `RuleContext` bound to the matched node

Replacements are collected during the pass and applied to the file text afterwards.
