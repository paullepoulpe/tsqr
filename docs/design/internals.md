# Internal Plumbing

This document describes the internal seams of the tsqr engine — how per-file state is structured, how `Fix`es lower to `TextEdit`s, and how parallelism is organized. It complements:

- [package-layout.md](package-layout.md) — package boundaries and public surface.
- [runner.md](runner.md) — orchestration and execution flow.
- [matcher.md](matcher.md), [replacement.md](replacement.md), [rule.md](rule.md), [import-matching.md](import-matching.md) — concept-level contracts.

## Per-file context

Every file processed in a run has a single **per-file context** object that owns:

- The parsed source file.
- The detected `ModuleSystem` for this file and the built `ImportMap`.
- A type checker — either the full-program checker when the file is covered by a `TsconfigPaths` program, or a single-file isolated checker otherwise. Never nil (see [rule.md](rule.md) — "Typed Rules").
- Mutable engine state accumulated during the walk: memoized `EnsureImport` results, tracked import references, the list of submitted `Fix`es (with their originating rule and diagnostic, if any).

The same object implements both `MatchContext` and `ReplacementContext`. These two interfaces stay separate at the contract level — they describe distinct concerns (matching vs replacement) — but one struct satisfies both because any reasonable implementation needs to share the same per-file state between matching and reification.

Sketch:

```go
// internal package
type fileContext struct {
    // inputs, set at construction
    sourceFile   *ast.SourceFile
    moduleSys    ModuleSystem
    importMap    *ImportMap
    checker      *checker.Checker
    hasFullTypes bool

    // mutable during walk / reification
    ensuredImports  map[importKey]string           // memoization for ctx.EnsureImport
    importRefs      map[*ImportEntry][]*ast.Node   // references discovered during the walk
    submittedFixes  []submittedFix                 // (rule, node, fix, diagnostic?)
}

// Implements MatchContext
func (c *fileContext) Imports() *ImportMap { return c.importMap }

// Implements ReplacementContext
func (c *fileContext) EnsureImport(m *Module, export string) string { /* see replacement.md */ }
```

The context is constructed at the start of per-file processing and released when the file's `FileResult` is emitted to the collector. It never crosses goroutine boundaries — one per file, owned by the goroutine processing that file.

`RuleContext` (the type rules see) holds a pointer to the file context plus the matched node and the owning rule's name. It forwards `Apply` / `Report` / `EnsureImport` / `TypeChecker` calls to the file context, and never exposes the file context directly. This keeps the rule-visible API surface narrow.

## The Fix-to-TextEdit pipeline

Each file goes through the same ordered pipeline. Rules and the engine each produce state at specific points; the pipeline ties them together.

```
 parse
   │
   ▼
 detect module system       ── ModuleSystem.Detect per candidate system (first match wins)
   │
   ▼
 build import map           ── moduleSys.BuildImportMap(sourceFile) → []ImportEntry
   │
   ▼
 acquire checker            ── full-program (if in a TsconfigPaths program) or isolated
   │
   ▼
 construct fileContext      ── owns all of the above plus empty mutable state
   │
   ▼
 register handlers per rule ── RuleFunc(executor) → Kinds(ctx) → kind-indexed + name-keyed maps
   │
   ▼
 walk AST (single pass)     ── for each node:
   │                          • fire kind-indexed handlers
   │                          • fire name-keyed handlers (Identifier / PropertyAccess)
   │                          • piggyback: track import references (fast name check → binder)
   │                          • handlers submit Fix values via ctx.Apply / ctx.Report
   ▼
 drain submitted fixes      ── for each submittedFix:
   │                          • for each Replace/InsertBefore/InsertAfter inside the Fix:
   │                            - drive Replacement.Reify(ctx, collectingWriter)
   │                            - collect ordered fragment list
   │                            - lower to TextEdits via structural anchoring
   │                          • record the set of nodes referenced by WriteNode fragments
   │                            (the "re-emitted" node set)
   │                          • record every (module, export) re-ensured via EnsureImport
   ▼
 classify import refs       ── per reference in importRefs:
   │                          • in any re-emitted subtree → LIVE
   │                          • in any Replace target span (and not live) → COVERED
   │                          • otherwise → LIVE (untouched)
   ▼
 dead-import removal        ── apply-mode only:
   │                          • specifier is dead iff: had ≥1 original ref,
   │                            all refs COVERED, not re-ensured
   │                          • moduleSys.RemoveSpecifier(entry) → TextEdits
   ▼
 conflict detection         ── on the combined TextEdit set (rule edits + dead-removal edits)
   │
   ▼
 emit FileResult            ── collector.OnFileResult(...)
```

### Why this order matters

- **Fix drain happens after the walk.** Rules submit Fixes during the walk; the engine does not reify them eagerly. Deferring reify means a rule's later `EnsureImport` calls can see names introduced by its earlier Fixes and vice-versa, and dead-import classification operates on the complete set of re-emitted subtrees for the file. It also means `Reify` can safely assume the file's full import map is stable.

- **Dead-import classification runs on the whole fragment set for the file.** A single reference may sit inside multiple Replace targets or re-emitted subtrees from different rules; liveness is the union across all Fixes.

- **Dead-import removal runs only in apply mode.** Per [import-matching.md](import-matching.md), there is no point producing phantom edits when fixes aren't being materialized. In lint-only mode the pipeline stops at "emit FileResult" with just the diagnostic records; TextEdit production is skipped.

- **Conflict detection is the last step before emit.** It operates on the fully lowered, post-diff, dead-removal-included TextEdit set. Overlap rules are in [replacement.md](replacement.md) — "Conflict detection".

### Engine-produced TextEdits

The engine produces TextEdits for two reasons:

1. Rule-submitted `Fix`es (Replace / InsertBefore / InsertAfter, lowered from Reify fragments).
2. Dead-import removal (`ModuleSystem.RemoveSpecifier`).

Both flow into the same conflict-detection pass. A rule-authored edit that overlaps a dead-import-removal edit is reported as a conflict (a `FileError` on the file's result). This is rare in practice: rules don't usually target import declarations, and when they do it's deliberate.

For attribution, rule-submitted edits carry their owning rule's name (used in diagnostic formatting and conflict messages). Dead-import edits are attributed to the engine itself, not to any rule.

### Error recovery boundaries

Per [runner.md](runner.md) — "Error Handling":

- A panic in a matcher's `Match`, a rule callback, or a Replacement's `Reify` is recovered at the per-file boundary. A `FileError` is appended to that file's result; other rules on the same file continue running.
- Parse errors and checker setup failures are also recovered at the per-file boundary.
- The pipeline for other files is not affected; the orchestrator continues driving parallel workers.

The recovery boundary is specifically **per (file, rule)** for callback / `Reify` failures and **per file** for parse / checker failures.

## Concurrency

### File-level parallelism

`Runner.Run` processes files in parallel goroutines (a worker pool sized to `GOMAXPROCS` by default; we can add a runner option to cap it if the need shows up). Each file's pipeline runs top-to-bottom on one goroutine from parse through emit — there is no mid-pipeline handoff between goroutines.

### State boundaries

| State | Scope | Concurrency |
|---|---|---|
| `fileContext` and everything it owns | Per file | Single-goroutine; no locking needed |
| `ImportMap`, `checker` for the file | Per file | Same |
| Submitted Fixes, import refs, ensured imports | Per file | Same |
| Pattern cache (parsed pattern ASTs) | Process-global | Read-heavy after warmup; must be safe for concurrent read + first-write (e.g., `sync.Map` or a locked map). Values are immutable once inserted. |
| Typed programs from `TsconfigPaths` | Process-global, set up once | Read-only after setup; per-file checker derivation is concurrent-safe per tsgo's checker contract |
| Corpus providers | Per run, built once in planning phase | Invoked once per type in planning; results cached before parallel file work begins |
| `ResultCollector.OnFileResult` | Called concurrently from file goroutines | Implementation must be thread-safe (explicitly documented in [runner.md](runner.md)) |

### What isn't shared

No rule state, Capture state, ImportMap, or fragment output crosses goroutines. This keeps the reasoning model simple: the only global state is explicitly documented above, and everything else is file-scoped and owned by one goroutine.

### Determinism

File processing is parallel, but each file's output is deterministic (same input + same rule set → same `FileResult`). Same-offset zero-width inserts compose in submission order (see [replacement.md](replacement.md) — "Conflict detection"), so this guarantee holds without caveats. Ordering of `OnFileResult` calls across files is *not* deterministic by design — the collector is responsible for aggregation if it cares about order (e.g., sort by filename before formatting).

## Extension seams

Third parties can plug into tsqr at several clearly-defined points. Each is spec'd in its own doc; this section is a map.

| Seam | Public type | Contract in | Notes |
|---|---|---|---|
| Custom matcher (child of Pattern) | `Matcher` | [matcher.md](matcher.md) | Only `Match` required. |
| Custom matcher (directly in `On`) | `TopLevelMatcher` | [matcher.md](matcher.md) | Must also implement `Indexable` and `Searchable`. |
| Name-keyed dispatch | `NamedIdentifier`, `NamedPropertyAccess` | [matcher.md](matcher.md) | Opt-in capability interfaces for narrower dispatch. |
| Custom Replacement | `Replacement` + `FragmentWriter` | [replacement.md](replacement.md) | `Reify(ctx, w)` is the single entry point; fragments drive structural diff + dead-import liveness. |
| File discovery | `PendingQuery`, per-query-type provider | [file-scoping.md](file-scoping.md), [runner.md](runner.md) | Providers pluggable via `Runner.ProviderOverrides`. |
| Module system | `ModuleSystem` | [import-matching.md](import-matching.md) | **Internal in v1**; ships as ESM + Closure built-ins. Promotable to public additively. |
| Result collection | `ResultCollector` | [runner.md](runner.md) | Must be thread-safe. |

Each of these surfaces has a stable contract. The ones marked "public" can be implemented by any third-party Go module that depends on tsqr; the ones marked "internal" are subject to change without notice until we explicitly promote them.

## Open implementation choices

A few items are deliberately left to implementation rather than fixed in this doc, because they don't affect the rule-author API or the per-file contract:

- **Worker pool sizing.** Default `GOMAXPROCS`; a `Runner.Concurrency` field can be added later.
- **Pattern cache eviction.** Likely unbounded — patterns are small and the working set is the set of distinct pattern strings in the binary, which is bounded by the rule-set size.
- **FragmentWriter buffering strategy.** `strings.Builder`-backed for the final render; a small inline slice for collecting fragment boundaries before the diff step. Concrete choice waits on benchmarks.
- **Per-goroutine rule instance cache.** Not in v1; see "Per-file rule setup" note in [runner.md](runner.md).
