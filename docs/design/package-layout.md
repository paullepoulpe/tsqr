# Package Layout

## Module Structure

tsqr is a **single Go module** (`github.com/<owner>/tsqr`). All core packages share one `go.mod` and one version.

A **separate module** in the same repo holds the standard rule set (e.g., `rules/` with its own `go.mod`). This keeps the core library free of rule-specific dependencies and lets rule updates version independently.

### Why single module

Multiple modules in one repo introduce painful overhead in Go:
- Cross-module changes require tagging and releasing dependencies before dependents can use them.
- Local development needs `replace` directives that must be stripped before publishing.
- Consumers must track compatible version combinations across modules.

A single module with multiple packages provides the same code organization without this friction.

## Package Organization

```
tsqr/                   # Root package — the rule-authoring API
                         # Matching:      Matcher, TopLevelMatcher, Indexable, Searchable,
                         #                NamedIdentifier, NamedPropertyAccess,
                         #                Pattern, Capture, CaptureVariadic, MatcherFunc,
                         #                Module, Import
                         # Replacement:   Replacement, FragmentWriter, NodeSpan,
                         #                SkipTriviaNode, Template,
                         #                Fix, Replace, InsertBefore, InsertAfter,
                         #                Combine, SkipTrivia
                         # Rules:         Rule, RuleContext, RuleFunc, On()
                         # File scoping:  PendingQuery, QueryProvider (public types only)

tsqr/runner/             # Runner, RunOptions, ResultCollector,
                         # FileResult, Diagnostic, FileError,
                         # RunMetrics, RuleCounters, PhaseTimings,
                         # PlanAware, SummaryAware (optional collector interfaces)
                         # Orchestration: file discovery, parallel execution,
                         # AST walking, result collection

tsqr/cli/                # Opt-in scaffolding for building CLI tools
                         # Formatters (text / json / sarif), Multi,
                         # Progress, Main, RegisterStandardFlags
                         # Not imported by tsqr/ or tsqr/runner/ — consumers opt in.

tsqr/internal/           # Implementation details not part of the public API
                         # fileContext (implements MatchContext + ReplacementContext),
                         # ImportMap, ImportEntry, LocalKind,
                         # ModuleSystem + esmSystem / closureSystem,
                         # fragment-to-TextEdit lowering, structural diffing,
                         # dead-import classification, conflict detection,
                         # pattern cache, kind-indexed dispatch, AST walking

rules/                   # Standard rule set (separate Go module)
                         # Curated, reusable rules that depend on tsqr/
```

### Public types recap

The rule-authoring API (`tsqr/`) exposes the types a rule author or custom-matcher author needs: interfaces rules plug into, built-in matchers and replacements, Fix factories, and Module metadata. `FragmentWriter` and `NodeSpan` are public because custom `Replacement` authors need to implement `Reify` and pass nodes to Fix factories; they aren't internal plumbing.

`ModuleSystem` is **internal in v1** per [import-matching.md](import-matching.md). Two built-in implementations ship in `tsqr/internal/`; the interface is promotable to public additively if a real "bring your own module system" need surfaces.

`Runner`, `ResultCollector`, and result types live in `tsqr/runner/` — orchestration is a separate concern from rule definition, and consumers may replace the runner entirely. See [internals.md](internals.md) for the engine-internal seams and the per-file pipeline.

## Design Rationale

### Fat root package

All rule-authoring types live in the root `tsqr/` package. Rule authors use a single import for everything they need to define matchers, replacements, and rules.

Splitting by concept (e.g., `tsqr/match`, `tsqr/replace`, `tsqr/imports`) would force rule authors to juggle 4-5 imports for a single rule — noisy with no practical benefit.

### Runner separated

The `Runner` is separated into `tsqr/runner/` because orchestration (file discovery, parallelism, result collection) is a different concern from rule definition. Consumers building custom tooling may want to use the rule-authoring API without the runner, or replace the runner entirely.

### Searchable is public

`Searchable` and `PendingQuery` are part of the public API so that custom matchers can participate in file scoping optimizations on equal footing with built-in matchers. There is no second-class citizen experience for third-party matchers.

## Consumer Usage

Rule authors create a Go module that depends on `tsqr`, write `RuleFunc`s, and compose them into a binary. The consumer's `go.mod` must include the shim `replace` block — see [tsgo-integration.md](tsgo-integration.md) — "Distribution to consumers".

```go
package main

import (
    "log"

    "github.com/paullepoulpe/tsqr"
    "github.com/paullepoulpe/tsqr/runner"

    "mycompany/rules"
)

func main() {
    r := runner.Runner{
        Rules: []tsqr.RuleFunc{
            rules.MigrateLogger,
            rules.BanDeprecatedAPI,
        },
    }
    if _, err := r.Run(runner.RunOptions{
        // files, autosearch config, etc.
    }); err != nil {
        log.Fatal(err) // fatal setup error; see runner.md — "Error Handling"
    }
}
```
