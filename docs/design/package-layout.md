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
                         # Matcher, Pattern, Capture, CaptureVariadic,
                         # MatcherFunc, Module, Import, Searchable,
                         # PendingQuery, IndexableMatcher,
                         # Replacement, Template,
                         # Rule, RuleContext, On()

tsqr/runner/             # Runner, ResultCollector, FileResult, RunOptions
                         # Orchestration: file discovery, parallel execution,
                         # AST walking, result collection

tsqr/internal/           # Implementation details not part of the public API
                         # ImportMap, kind-indexed dispatch, pattern parsing,
                         # placeholder preprocessing, AST walking internals

rules/                   # Standard rule set (separate Go module)
                         # Curated, reusable rules that depend on tsqr/
```

## Design Rationale

### Fat root package

All rule-authoring types live in the root `tsqr/` package. Rule authors use a single import for everything they need to define matchers, replacements, and rules.

Splitting by concept (e.g., `tsqr/match`, `tsqr/replace`, `tsqr/imports`) would force rule authors to juggle 4-5 imports for a single rule — noisy with no practical benefit.

### Runner separated

The `Runner` is separated into `tsqr/runner/` because orchestration (file discovery, parallelism, result collection) is a different concern from rule definition. Consumers building custom tooling may want to use the rule-authoring API without the runner, or replace the runner entirely.

### Searchable is public

`Searchable` and `PendingQuery` are part of the public API so that custom matchers can participate in file scoping optimizations on equal footing with built-in matchers. There is no second-class citizen experience for third-party matchers.

## Consumer Usage

Rule authors create a Go module that depends on `tsqr`, write `RuleFunc`s, and compose them into a binary:

```go
package main

import (
    "tsqr/runner"
    "mycompany/rules"
)

func main() {
    r := runner.Runner{
        Rules: []tsqr.RuleFunc{
            rules.MigrateLogger,
            rules.BanDeprecatedAPI,
        },
    }
    r.Run(runner.RunOptions{
        // files, autosearch config, etc.
    })
}
```
