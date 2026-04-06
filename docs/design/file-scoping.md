# File Scoping

## Problem

Processing every file in a project is wasteful when rules are declarative enough to determine which files are relevant upfront. A rule matching `Import{Module: "old-logger"}` only needs to run on files that reference `"old-logger"`.

## Design

### Searchable Matchers

Matchers that can narrow the file set implement the `Searchable` interface:

```go
type Searchable interface {
    PendingQuery() PendingQuery
}
```

This is invisible to the rule author — they just write `&tsqr.Module{Path: "old-logger"}`. The matcher internally knows how to produce a query.

### PendingQuery

A `PendingQuery` is a self-contained, batchable query that knows how to resolve itself into a file set:

```go
type PendingQuery interface {
    // Merge another query of the same concrete type into this one
    Merge(other PendingQuery)
    // Execute the (potentially merged) query, return the file set
    Execute() ([]string, error)
}
```

Each matcher type provides its own `PendingQuery` implementation. For example, `Import` produces an `importQuery` that searches for module paths. A hypothetical `Symbol` matcher would produce a `symbolQuery` that queries a code index. Each implementation brings its own backend — the engine never sees it.

### Sub-matchers

`Pattern` delegates to its child matchers. If a child is `Searchable`, `Pattern` uses its query. Multiple children's queries are intersected.

### Engine Pipeline

The engine orchestrates file scoping generically:

```
1. Planning: call RuleFuncs with RulePlanners, collect TopLevelMatchers (and their Searchable queries)
2. Group: group PendingQuery objects by concrete Go type
3. Merge: within each group, merge all queries into one batched query
4. Execute: call Execute() on each merged query → file set per group
5. Combine: union file sets across all handlers → final files to process
```

The engine never looks inside the queries. It groups by type, merges, and executes.

File sets are **unioned** across handlers because each `On()` handler is independent — a file is relevant if *any* handler could match in it. Within a single handler that has multiple `Searchable` sub-matchers (e.g., a `Pattern` with two `Import` children), those sub-matcher queries are **intersected** (a file must satisfy all sub-matchers for that handler to match).

### Batching

Queries of the same concrete type are merged into a single batch. For example, if 50 rules reference different modules, all their `importQuery` objects merge into one query that searches for all 50 module paths in a single call.

### Soundness

File scoping is always sound because `On()` requires a `TopLevelMatcher`, which includes `Searchable`. Every handler registered with `On()` provides a `PendingQuery`, so there is no fallback to "all files." If a matcher cannot express a file-scoping query, it cannot be used with `On()`.

### Indexed Matchers

For matchers backed by a code index (rather than text search), the `PendingQuery` can return not just file paths but also positions within those files. The matcher stores these results internally and uses them in `Match()` for fast position-based lookups instead of structural matching.

This is transparent to the engine — it still just calls `PendingQuery.Execute()` for file sets. The position optimization is internal to the matcher.
