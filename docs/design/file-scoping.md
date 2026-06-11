# File Scoping

## Goal

File scoping is a **sound over-approximation** of the files a rule could match against. The runner visits every file where a rule *might* match (possibly more), never fewer. To rule authors it should look as if rules ran against every file in the corpus — `Searchable` is an invisible performance optimization.

Soundness property: every file that could possibly match is included.
Performance assumption: even coarse queries return orders of magnitude fewer files than the full corpus.

## Invariants

- In autosearch mode, every matcher registered via `On()` must produce *some* bounded query — there is no "scan all files" fallback. An unboundable matcher is a fatal planning-phase error, unless its rule declares `RequireExplicitFiles()` (see [rule.md](rule.md) — "File Requirements"), in which case the whole rule is skipped for the run, with a warning. (With an explicit `Files` list, queries are not consulted and unboundable matchers run normally.)
- Over-approximation is always sound. Tight queries are a performance optimization; coarse queries are correct.

## Searchable

Matchers that participate in file scoping implement `Searchable`:

```go
type Searchable interface {
    PendingQuery() PendingQuery
}
```

`TopLevelMatcher` embeds `Searchable`, so every matcher passed to `On()` is `Searchable` by construction.

## PendingQuery and Providers

A `PendingQuery` is opaque data owned by the matcher author. The engine never interprets it directly.

```go
type PendingQuery interface {
    // Marker — no methods the engine calls directly.
}
```

One value is special: **`tsqr.Unbounded`**, a distinguished `PendingQuery` meaning "no bounded query exists for this matcher". Matchers that cannot scope (e.g., a `Pattern` with no narrowing information) return it from `PendingQuery()` rather than failing at construction. The consequence is decided at planning time by the owning rule's file requirement — see [rule.md](rule.md) — "File Requirements" and "Pattern with no narrowing information" below. `Unbounded` is never passed to a provider.

Queries are **executed by providers**, not by the queries themselves. Each concrete `PendingQuery` Go type is associated with exactly one provider instance per run:

```go
type QueryProvider interface {
    // Execute a batch of queries of this provider's query type.
    // Returns the union of files that any of these queries could match.
    Execute(queries []PendingQuery) ([]string, error)
}
```

### Why providers, not per-query Execute

- A provider owns a backend (grep client, code index, LSP connection). It is configured once per run and reused for every query of its type.
- Providers receive whole batches, so they can coalesce many queries into one backend call (e.g., one grep invocation that searches for all 50 substrings across the corpus).

### Grouping and execution

The engine groups queries by the concrete Go type of the `PendingQuery`. For each group:

1. Resolve the provider for that type (see below).
2. Hand the provider the full batch of queries of that type from all rules.
3. Receive a file set back.

The final file list is the **union of all groups' file sets**. Intersection across handlers is not attempted — it is always sound to over-approximate, and batching by type deliberately loses handler boundaries in exchange for maximal coalescing.

### Provider resolution

By default, providers are resolved invisibly:

- A query type declares how to create its provider (e.g., a factory function associated with the type).
- The engine calls the factory once per run, on first use of a query of that type, and caches the instance.

The `Runner` exposes two optional hooks for non-default cases:

```go
type Runner struct {
    Rules             []RuleFunc
    ProviderOverrides map[reflect.Type]QueryProvider // keyed by query Go type
    Config            Config                         // passed to default factories
}
```

- `ProviderOverrides` lets tests inject fakes or users swap backends (grep → code index → LSP).
- `Config` is a configuration bag passed to default factories (corpus root, auth, endpoints, etc.).

Rule-authoring code never references providers — matchers don't take them at construction, queries don't carry them. This keeps rule definitions pure and portable across environments.

## Shared Query Types

### TextQuery

`TextQuery` is the one query type tsqr ships. It represents "files containing any of these substrings" and is backed by a default grep/ripgrep provider over a configured corpus root.

```go
type TextQuery struct {
    Substrings []string
}
```

Composing matchers (e.g., `Pattern`) rely on `TextQuery` because they can build it generically from literal identifiers in their input. `Import` also scopes via `TextQuery`, built from the module's system identifiers (see [import-matching.md](import-matching.md) — "File Scoping"). Custom matchers may use it too when a richer query type isn't warranted.

### Custom query types

Matcher authors may define their own `PendingQuery` types alongside their matcher and ship a provider. Typical cases: a `SymbolIndexQuery` backed by a code index, a `TypeQuery` backed by tsgo's type checker. These are opaque to the engine; they participate in scoping exactly like `TextQuery` — grouped by Go type, executed by their provider, unioned into the final file set.

Matchers should pick the richest query type their backend supports; if no richer backend is configured, falling back to `TextQuery` is the correct over-approximation.

## Pattern and Composition

`Pattern` is a composing matcher. Its `PendingQuery` is a composed query that:

- Extracts the literal identifiers from the parsed pattern AST and treats them as a `TextQuery`.
- Collects the `PendingQuery` of every `Searchable` child (e.g., `Import` placeholders).
- Represents the **intersection** of all of the above.

The composed query is opaque to the engine. Its `Execute()` (via its own provider) resolves the sub-queries internally, intersects the results, and returns the file set.

Consequence: queries contained inside a `Pattern` are not batched with queries of the same type from other handlers. This is an accepted cost — Pattern-local intersection yields tighter scoping for that one handler, and cross-handler batching at the engine level still applies to non-Pattern queries.

### Pattern with no narrowing information

A pattern with no literal identifiers and no `Searchable` children — e.g., `Pattern("%e", cap)` with a plain `Capture` — has no way to produce a bounded query. Construction still succeeds; the pattern's `PendingQuery()` returns the `Unbounded` sentinel, and the consequence is decided when a query is actually needed:

- **Explicit `Files` run** — queries are never consulted; the pattern runs normally.
- **Autosearch run, rule declares `RequireExplicitFiles()`** — the whole rule is skipped for the run, with a warning ([rule.md](rule.md) — "File Requirements").
- **Autosearch run, rule undeclared** — fatal planning-phase error. Such patterns are almost always mistakes (matching any expression in any file is pathological); forcing the author to either narrow the pattern or declare the requirement is the right default.

## Engine Pipeline

```
1. Planning: call RuleFuncs with RulePlanners; collect TopLevelMatchers registered
   via On() and each rule's file requirement.
2. Collect queries: call Searchable.PendingQuery() on each registered matcher.
3. Handle Unbounded queries: skip the owning rule for the run (if it declared
   RequireExplicitFiles) or abort with a fatal planning error (if not).
4. Group remaining queries by concrete Go type of PendingQuery.
5. Per group: resolve provider (override → cached factory result → first-use factory call);
   call provider.Execute(batch).
6. Union file sets across all groups → final file list.
7. Reject at step 5 if any query type has no registered provider or factory.
```

The engine treats every `PendingQuery` as opaque data: it groups, dispatches to providers, and unions results. It does not know about AND/OR composition, intersection, or individual query semantics.
