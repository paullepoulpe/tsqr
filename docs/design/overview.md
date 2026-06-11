# tsqr — TypeScript Query and Replace

## Overview

tsqr is a Go library for writing linters and refactoring tools for TypeScript and JavaScript. It is built on top of Microsoft's [tsgo](https://github.com/microsoft/typescript-go) compiler.

Users write **rules** in Go. Each rule uses a pattern-matching DSL to find AST structures in TS/JS code, and can report diagnostics and/or apply automated code transformations.

## Goals

- Clean, composable API for expressing lint rules and codemods
- Pattern DSL that reads like the TS/JS code it matches
- Positional binding of matched AST nodes to Go variables
- Support for both reporting (linting) and rewriting (refactoring)
- Built on tsgo's parser and AST for full TypeScript fidelity

## Example

```go
func MigrateLogger(r tsqr.Rule) {
    r.SetName("migrate-logger")
    r.SetDescription("Replace oldLogger with newLogger")

    oldLoggerMod := &tsqr.Module{ESM: "old-logger", Closure: "my.old.logger"}
    newLoggerMod := &tsqr.Module{ESM: "new-logger", Closure: "my.new.logger"}

    oldLog := oldLoggerMod.Export("log")
    newLog := newLoggerMod.Export("log")
    msg := &tsqr.Capture{}

    r.On(tsqr.Pattern("%e(%e)", oldLog, msg), func(ctx *tsqr.RuleContext) {
        ctx.Report(
            ctx.Node(),
            "Use new-logger instead.",
            tsqr.Replace(ctx.Node(), tsqr.Template("%e(%e)", newLog, msg)),
        )
    })
}
```

## Architecture

### Matching

The core abstraction is the **`Matcher` interface** — given a tsgo AST node, it returns whether the node matches. Everything composes through this interface. ([matcher.md](matcher.md))

- **`Matcher`** — Core interface: `Match(ctx MatchContext, node *ast.Node) bool`. User-extensible.
- **`Pattern`** — Structural matcher using a TS/JS DSL with placeholders (`%e`, `%s`, `%_`). Each placeholder delegates to a child `Matcher`. ([pattern-dsl.md](pattern-dsl.md))
- **`Capture`** — A `Matcher` that always matches and stores the matched node. Also implements `Replacement`.
- **`Import`** — A `Matcher` that matches references to a specific module export, regardless of import style. Also implements `Replacement`. ([import-matching.md](import-matching.md))
- **`MatcherFunc`** — Convenience adapter for using a function as a `Matcher`.

### Extended Interfaces

Two interfaces extend matching for performance and file discovery:

- **`Indexable`** — Declares which AST `Kind`s a matcher triggers on, enabling kind-indexed dispatch.
- **`Searchable`** — Provides a `PendingQuery` for file discovery via autosearch. ([file-scoping.md](file-scoping.md))
- **`TopLevelMatcher`** — Combines `Matcher`, `Indexable`, and `Searchable`. Required by `Rule.On()`.

### Replacement

- **`Replacement`** — Core interface: `Reify(ctx ReplacementContext, w FragmentWriter)`. Emits a sequence of literal-text and node-reference fragments that the engine turns into minimal edits. ([replacement.md](replacement.md))
- **`Template`** — Composes `Replacement`s using a TS/JS template with placeholders, mirroring `Pattern`.
- **`Capture`** and **`Import`** are dual-role — they implement both `Matcher` and `Replacement`.
- **Replacement diffing** — The engine exploits fragment structure to anchor re-emitted node subtrees, producing minimal `TextEdit`s and avoiding false conflicts.

### Rules

- **`Rule`** — Interface received by `RuleFunc`. Has two implementations: `RulePlanner` (planning phase) and `RuleExecutor` (per-file execution). ([rule.md](rule.md))
- **`RuleContext`** — Passed to `On()` callbacks. Provides `Report()`, `Replace()`, `InsertBefore()`, `InsertAfter()`, and access to `Node()`, `SourceFile()`, `TypeChecker()`.
- **Typed rules** — Rules call `RequireTypes(req)` with `Never` / `WhenAvailable` / `Always` to declare how much they depend on type information. The runner sets up a typed program if any rule asks for `WhenAvailable` or `Always`. `ctx.TypeChecker()` always returns a checker — a full program checker for typed files, a single-file isolated one for untyped files.
- **File requirements** — Rules whose matchers can't produce a bounded file query declare `RequireExplicitFiles()`: they run only with an explicit file list and are skipped (with a warning) in autosearch runs. ([rule.md](rule.md))

### Runner

The **`Runner`** orchestrates execution in two phases: ([runner.md](runner.md))

1. **Planning** — Calls each `RuleFunc` with a `RulePlanner` to collect `TopLevelMatcher`s and determine file set (via autosearch) and whether type-checking is needed.
2. **Per-file processing** — Calls each `RuleFunc` with a `RuleExecutor` per file. Parses, builds import map, walks AST with kind-indexed dispatch, fires callbacks, collects results.

Two file input modes: explicit file list, or autosearch via a corpus and `Searchable` matchers.

### Import Management

- **Import map** — Built per-file from import declarations, stores declaration nodes for scope-aware resolution. ([import-matching.md](import-matching.md))
- **Auto-import** — `ReplacementContext.EnsureImport()` adds imports as needed during replacement.
- **Dead import removal** — After replacements, the engine removes import specifiers with no surviving references (scope-aware, using tsgo's binder).

## Package Layout

Single Go module. Fat root package (`tsqr/`) for the rule-authoring API, `tsqr/runner/` for orchestration, `tsqr/cli/` for opt-in CLI scaffolding, `tsqr/internal/` for implementation details. Standard rules in a separate module (`rules/`). ([package-layout.md](package-layout.md))

For the engine's internal seams — per-file context struct, the Fix-to-TextEdit pipeline, concurrency model, and extension-seam map — see [internals.md](internals.md). For CLI-building scaffolding (formatters, progress, `cli.Main`), see [cli.md](cli.md).

## tsgo Integration

tsgo's packages are under `internal/`, preventing direct import by external Go modules. We adopt the **shim approach** used by [tsgolint](https://github.com/typescript-eslint/tsgolint): code-generated shim packages that re-export tsgo's internal types via type aliases and `//go:linkname`. This allows tsqr to use tsgo's AST types directly (`*ast.Node`, `ast.Expression`, etc.) without forking. ([tsgo-integration.md](tsgo-integration.md))

## Testing

Snapshot-based testing with `.expected` and `.diagnostics` files. A `TestRule` helper runs rules against `testdata/` directories. ([testing.md](testing.md))

## Status: spec vs implementation

These documents are the **specification**; the working system implements a
type-aware subset. Checked items in [TODO.md](TODO.md) mean *design resolved*.
Conformance at a glance (see [`../../README.md`](../../README.md) for the
implemented surface):

| Area | Spec | Implementation status |
|---|---|---|
| Typed rules (`RequireTypes` Never/WhenAvailable/Always, checker always present) | [rule.md](rule.md) | **Implemented** — real tsgo checker via `internal/program` + shims; `ctx.TypeChecker()`/`HasFullTypes()` |
| Type-aware matching (`Capture.Constraint`, `CouldBe`, confidence) | [matcher.md](matcher.md), [safety-web.md](safety-web.md) | **Implemented** — `Constraint` field; `CouldBe` uses real assignability; high/low-confidence diagnostics |
| Pattern DSL (`%e`/`%s`/`%_`, variadic, optional-chaining lenient) | [pattern-dsl.md](pattern-dsl.md) | **Implemented** (prototype matcher) — explicit kinds + generic fallback |
| Runner (typed program, per-file recovery, diagnostic dedup) | [runner.md](runner.md) | **Implemented** for explicit files; sequential; no autosearch/metrics yet |
| safety-web CLI (check/fix/lsp/version, text/json/sarif, exemptions) | [safety-web.md](safety-web.md), [cli.md](cli.md) | **Implemented** in `rules/cmd/safety-web` |
| LSP server + VS Code launcher | [ide-integration.md](ide-integration.md) | **Implemented** — stdio JSON-RPC server; thin extension in `editors/` |
| shim distribution (tagged nested modules) | [tsgo-integration.md](tsgo-integration.md) | **Implemented via local `replace`**; publishing tags is the remaining step |
| Matching: name-keyed dispatch (`NamedIdentifier`/`NamedPropertyAccess`) | [matcher.md](matcher.md) | Not implemented — kind-only dispatch (deferred pending metrics) |
| Replacement (`Reify` fragments, `Fix` values, structural diffing) | [replacement.md](replacement.md) | Not implemented — string-based `Replacement.Text()` + character diff |
| Imports (Closure, `EnsureImport` resolution, scope-aware dead-import removal) | [import-matching.md](import-matching.md) | Partial — ESM-only map, no Closure/liveness |
| Autosearch / file scoping / `RunMetrics` | [file-scoping.md](file-scoping.md), [runner.md](runner.md) | Not implemented — explicit files only |
| Testing (txtar fixtures, `typed` directive) | [testing.md](testing.md) | Prototype — single-file fixtures (typed program built per fixture) |
