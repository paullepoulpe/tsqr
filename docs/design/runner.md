# Runner

## Entry Point

The `Runner` struct is the entry point for executing rules against files.

```go
type RuleFunc func(r Rule)

type Runner struct {
    Rules             []RuleFunc
    Collector         ResultCollector
    ProviderOverrides map[reflect.Type]QueryProvider // optional — test/backend swap
    Config            Config                         // optional — passed to default provider factories
}
```

The runner supports two modes of file input:

- **Explicit files**: A list of file paths to process.
- **Autosearch**: File discovery via `Searchable` matchers (see [file-scoping.md](file-scoping.md)). Query types resolve to providers (default factories per type, overridable via `ProviderOverrides`). Providers talk to whatever backend they are configured for — grep, code index, LSP — invisibly to rule authors.

```go
func (runner *Runner) Run(opts RunOptions) (RunMetrics, error)

type RunOptions struct {
    Files          []string // Explicit file list — if empty, autosearch is used
    TsconfigPaths  []string // tsconfig files used to set up typed programs
    SilentUntyped  bool     // suppress the per-file notice when Always rules skip
    Profile        bool     // populate RunMetrics.PhaseTimings; see "Metrics and observability"
}
```

In autosearch mode, the runner collects `PendingQuery`s from all `On()` registrations, groups them by concrete Go type, hands each group to its provider, and unions the returned file sets. There is no "scan all files" fallback. Rules whose matchers can't produce a bounded query declare `RequireExplicitFiles()` and are skipped in autosearch runs; an unboundable matcher in an undeclared rule is a fatal planning error (see [rule.md](rule.md) — "File Requirements"). Over-approximation is allowed and expected; the file set is sound (every file where a rule could match is included), not minimal.

Results are streamed to the `ResultCollector` as each file is processed — the runner does not buffer all results in memory or write to disk.

## Typed Programs

When any rule requires types (see [rule.md](rule.md) — `RequireTypes` with `WhenAvailable` or `Always`), the runner sets up **typed programs** from `TsconfigPaths`.

### Discovery and scoping

- **Explicit only.** `TsconfigPaths` is a list of paths. The runner does not walk the filesystem looking for `tsconfig.json` and does not infer paths from the file set. Users who want types supply paths directly.
- **One program per listed tsconfig.** The runner loads each path into an independent typed program via tsgo.
- **Orthogonal to file discovery.** `Files` / autosearch determines *which files to process*. `TsconfigPaths` determines *how to type them*. The two sets are independent; a file processed by the runner does not need to be in any tsconfig's include set, and a file in a tsconfig that isn't surfaced by Corpus or `Files` is not processed.

### Per-file routing

For each processed file, the runner finds the first program whose tsconfig covers the file (via that tsconfig's `include` / `files` / `exclude` semantics, as interpreted by tsgo).

- **Covered** → the file's checker is the full program checker. `ctx.HasFullTypes()` is true.
- **Not covered by any program** → the file's checker is a single-file isolated checker. `ctx.HasFullTypes()` is false. Rules requiring `Always` are skipped on this file.

### Notices for skipped `Always` rules

When an `Always` rule is skipped on a file because no tsconfig covers it, the runner emits a notice through the `ResultCollector`, one per `(file, rule)` pair. This surfaces typed-coverage gaps without failing the run. `RunOptions.SilentUntyped` suppresses these notices for workflows that don't care.

The notice shape is analogous to a `Diagnostic` but tagged as a notice — runners / CLIs present them differently from real diagnostics.

### Skipped explicit-files-only rules

In autosearch runs, rules that declared `RequireExplicitFiles()` are skipped for the entire run ([rule.md](rule.md) — "File Requirements"). Unlike `Always`-rule skips this has no per-file granularity, so it doesn't flow through the collector: the skipped rule names are recorded on `RunMetrics.SkippedRules`, and `cli.Main` prints a one-line stderr warning per skipped rule (see [cli.md](cli.md)). Running with explicit `Files` is the way to include those rules.

## ResultCollector

```go
type ResultCollector interface {
    OnFileResult(result *FileResult)
}

type FileResult struct {
    File         string
    Diagnostics  []Diagnostic
    Replacements []TextEdit
    AddedImports []AddedImport
    Errors       []FileError  // per-file failures — parse errors, recovered rule panics, etc.
}

type Diagnostic struct {
    File          string
    Node          *ast.Node
    Message       string
    Rule          string
    LowConfidence bool // set via ctx.ReportLowConfidence; rendered as a warning (see cli.md, testing.md)
}

type FileError struct {
    File    string
    Rule    string // empty for non-rule-attributable errors (parse, type setup)
    Message string
    Err     error  // wrapped underlying error, if any
}
```

### Optional collector capabilities

Collectors may implement additional capability interfaces to get notified of lifecycle events beyond per-file results:

```go
// Called once, after the planning phase completes and before any per-file
// processing starts. Consumers use this to size progress bars or
// pre-allocate buffers.
type PlanAware interface {
    OnPlanComplete(totalFiles int)
}

// Called once, after all files have been processed and the RunMetrics
// have been finalized. Consumers use this for summary output.
type SummaryAware interface {
    OnRunComplete(metrics RunMetrics)
}
```

The runner type-asserts these interfaces on the collector and invokes them if implemented. Collectors that don't implement them are invoked only via `OnFileResult` (existing behavior).

## Metrics and observability

`Runner.Run` tracks lightweight counters during every run and returns a `RunMetrics` value. Phase-level timings and per-rule wall clock are gated behind an opt-in `Profile` flag to avoid `time.Since` overhead on high-frequency paths.

```go
func (runner *Runner) Run(opts RunOptions) (RunMetrics, error)

type RunMetrics struct {
    // Counters — always tracked, always-on atomic increments
    FilesProcessed     int
    NodesVisited       int64
    HandlersFired      int64
    MatchesProduced    int64
    FixesSubmitted     int64
    TextEditsEmitted   int64
    DeadImportsRemoved int64
    Conflicts          int64

    // Rules skipped for the whole run — RequireExplicitFiles rules in an
    // autosearch run. Empty in explicit-Files runs.
    SkippedRules []string

    // Per-rule counters
    PerRule map[string]RuleCounters

    // Phase timings — populated only when RunOptions.Profile is true
    PhaseTimings *PhaseTimings
}

type RuleCounters struct {
    HandlersFired   int64
    MatchesProduced int64
    FixesSubmitted  int64
}

type PhaseTimings struct {
    Parse          time.Duration
    ImportMapBuild time.Duration
    CheckerSetup   time.Duration
    Walk           time.Duration
    ReifyDiff      time.Duration
    DeadRemoval    time.Duration
    ConflictCheck  time.Duration
    PerRule        map[string]time.Duration // per-rule wall clock (Match + Reify)
}
```

### Counters (always on)

Counters are tracked with atomic increments and cost a few nanoseconds per update — negligible compared to AST walking, import-map construction, or type checking. They are always populated on the returned `RunMetrics`.

### Timings (opt-in)

Enable via `RunOptions.Profile = true`. When enabled:

- Each per-file phase is wrapped with start/end timestamps; values aggregate across files.
- Per-rule wall clock is measured by wrapping each `Match` and `Reify` call with `time.Since` and summing per rule name.

When `Profile` is false, `RunMetrics.PhaseTimings` is nil. Consumers that don't care about timing pay zero overhead.

### pprof integration

The runner annotates goroutine work with `runtime/pprof` labels (rule name, phase) regardless of the `Profile` flag. External pprof profiling thus attributes cleanly to rules and phases without requiring framework-side timing. Label overhead is negligible and always worth paying.

### Why this shape

Each of these measurements maps to a deferred design decision (listed in [internals.md](internals.md) "Open implementation choices" and [runner.md](runner.md) "d. Set up all rules"):

- `PhaseTimings.Walk` vs `PhaseTimings.ReifyDiff` — whether structural diffing actually pays off vs. the walk cost.
- `PerRule` — identifies slow rules so rule authors can tune.
- `HandlersFired` vs `MatchesProduced` ratio — hit rate of kind-indexed dispatch; tells us whether name-keyed dispatch is earning its keep.
- `TextEditsEmitted` vs `FixesSubmitted` — average edits per fix, a proxy for structural diff effectiveness.
- `DeadImportsRemoved` — raw volume of dead-import activity, useful for validating the import-cleanup feature.

If a measurement doesn't map to a design decision or a user-facing concern, it doesn't go in. `RunMetrics` is intentionally narrow.

The collector receives raw diagnostics and replacements per file. It's up to the caller to decide what to do with them (apply replacements, print diagnostics, aggregate, etc.).

Since files are processed in parallel, `OnFileResult` may be called concurrently from multiple goroutines — the collector implementation must be safe for concurrent use.

## Error Handling

tsqr draws a hard line between **construction-time programmer errors** and **runtime failures**.

### Construction — panic

Factories called at rule-definition time panic on invalid input. These are programmer errors caught by the first test run, not conditions a caller can reasonably recover from:

- `tsqr.Pattern("...")` — malformed pattern string, placeholder / matcher count mismatch.
- `tsqr.Template("...")` — same shape as `Pattern`.
- `tsqr.Replace(node, r)` / `InsertBefore` / `InsertAfter` — nil node.

This follows the `regexp.MustCompile` convention. If dynamic patterns ever surface a real need for an error-returning variant (e.g., `ParsePattern(string) (TopLevelMatcher, error)`), that's an additive change we can make then.

### Runtime — errors and the collector

The `error` returned by `Runner.Run(opts)` is reserved for **fatal / unrecoverable** setup conditions:

- Malformed `RunOptions` (conflicting fields, missing required data).
- tsconfig load failures when a typed program was requested.
- Missing provider for a required `PendingQuery` type.
- An `Unbounded` query from a rule that did not declare `RequireExplicitFiles()`, in an autosearch run (see [rule.md](rule.md) — "File Requirements").
- Total inability to start (permission, invalid working directory).

Everything else — file parse errors, checker failures on a single file, panics from rule callbacks or matcher `Match` methods — is **per-file recoverable**. The runner catches it at the per-file boundary, records a `FileError` on that file's `FileResult`, and continues. Parallel file processing is unaffected.

### Rule callbacks

`func(ctx *RuleContext)` has no `error` return. A panic from a callback — or from a matcher's `Match` during dispatch — is caught at the per-file boundary:

1. A `FileError` is appended to the file's result, with `Rule` set to the offending rule when attributable.
2. Other rules continue running on the same file.
3. The per-file `FileResult` (possibly carrying diagnostics and edits from surviving rules, plus the error entry) is delivered to the collector.

This prevents one buggy rule from halting an entire run while still making failures visible.

### What consumers do

Most consumers should:

- Fail the overall run if `Run` returns a non-nil error (something is structurally broken).
- Decide based on policy whether `FileError` entries anywhere in the stream should cause a non-zero CLI exit (typical: yes for lint mode, no for best-effort codemods).

## Execution Flow

### 1. Planning phase

The runner calls each `RuleFunc` with a `RulePlanner` to collect metadata and `TopLevelMatcher`s:

```go
for _, ruleFunc := range runner.Rules {
    planner := &RulePlanner{}
    ruleFunc(planner)
    // planner.matchers contains all TopLevelMatchers registered via On()
    // planner.requiresTypes indicates if type-checking is needed
}
```

`RulePlanner` implements the `Rule` interface but only collects matchers — it ignores callbacks and does not build the kind-indexed handler map. This phase extracts:

- All `PendingQuery`s from the collected matchers (for autosearch file discovery)
- Each rule's `RequireTypes` level (to determine if a typed program is needed)
- Each rule's `RequireExplicitFiles` declaration (to decide skip-vs-error for `Unbounded` queries in autosearch runs)

### 2. File discovery

Either use the explicit file list from `RunOptions.Files`, or run autosearch:

1. Collect all `Searchable` matchers from all planners (via `On()` registrations).
2. Call `PendingQuery()` on each. For `Unbounded` queries: skip the owning rule for the run (if it declared `RequireExplicitFiles()`) or fail the run (if not).
3. Group the remaining queries by concrete Go type.
4. For each group, resolve a provider (override → cached factory → first-use factory call) and call `provider.Execute(batch)`.
5. Union file sets across all groups → final file list.

File scoping is a sound over-approximation: every file where a rule might match is included, possibly more. See [file-scoping.md](file-scoping.md) for the full model, including `PendingQuery`, providers, shared query types (`TextQuery`), and how `Pattern` composes its children's queries.

### 3. Per-file processing (parallel)

Files are processed concurrently using goroutines. For each file:

#### a. Parse

Parse the file with tsgo's `parser.ParseSourceFile()` → `*ast.SourceFile`.

#### b. Build import map

Scan the file's top-level import declarations and build an `ImportMap` for the file.

#### c. Build context

Create the per-file context struct (implements both `MatchContext` and `ReplacementContext`).

#### d. Set up all rules

For each `RuleFunc`:

1. Create a fresh `RuleExecutor` with the per-file context attached.
2. Call the `RuleFunc` — this creates fresh `Capture` instances and calls `On()`, which uses the context to query `Kinds(ctx)` and build the Kind-indexed handler map.
3. Merge the rule's handlers into a combined map.

Per-file rule setup is deliberately simple — each file pays the full cost of `RuleFunc` invocation and `Kinds(ctx)` queries. Most of that work is file-invariant (matcher tree construction, pattern parsing, static kind derivation) and could in principle be done once per worker goroutine with Capture reset between files. That optimization is held off for v1 until benchmarks show it matters; it is fully additive (no API change, no new rule-author concepts) when needed. Pattern parsing is already cached globally (see "Rule Lifecycle" below), which covers the highest-frequency chunk of this work.

```go
combinedHandlers := make(map[ast.Kind][]handler)

for _, ruleFunc := range runner.Rules {
    executor := &RuleExecutor{
        handlers: make(map[ast.Kind][]handler),
        ctx:      fileCtx,
    }
    ruleFunc(executor)

    for kind, handlers := range executor.handlers {
        combinedHandlers[kind] = append(combinedHandlers[kind], handlers...)
    }
}
```

#### e. Walk the AST (single pass)

Walk the AST once using the combined handler maps. Handlers are registered under two indexes — a kind-only map and a `(kind, name)` map for handlers that opted into name-keyed dispatch via `NamedIdentifier` / `NamedPropertyAccess` (see [matcher.md](matcher.md)):

```go
walkAST(sourceFile, func(node *ast.Node) {
    // Kind-only handlers: fire for every node of this Kind.
    for _, h := range combinedHandlers[node.Kind] {
        fire(h, node)
    }
    // Name-keyed handlers: only for Identifier / PropertyAccessExpression nodes.
    if name, ok := nameOf(node); ok {
        for _, h := range combinedHandlersByName[nameKey{node.Kind, name}] {
            fire(h, node)
        }
    }
})
```

`nameOf` returns the identifier text for `KindIdentifier` and the property name text for `KindPropertyAccessExpression`; it yields `false` for other kinds.

#### f. Check for conflicts

Lower all submitted fixes to `TextEdit`s and report overlapping character ranges as conflicts (see [replacement.md](replacement.md) — "Conflict detection").

#### g. Emit results

Call `Collector.OnFileResult()` with the file's diagnostics and replacements.

### Single-pass execution

A run consists of **one** AST walk per file. Replacements produced by rules are collected during the walk and applied to the file text once at the end; they are **not** re-scanned by other rules in the same run.Consequences:

- A rule cannot depend on another rule's output materializing first. Rules that need cleanup after a transformation (e.g., collapsing a new empty block) must express that in their own `Replacement`, not rely on a second rule.
- Conflict detection runs once, on the flat set of `TextEdit`s produced in the pass. The state space stays bounded.
- Termination is trivial. No possibility of rule pairs ping-ponging in a loop.

This is a deliberate simplicity choice; if iterative codemods turn out to be common, the runner may later grow an option to re-run until a fixed point (with a safety cap on rounds). Until then, users who need multi-pass behaviour run the tool more than once.

## Rule Lifecycle

The `RuleFunc` is called in two phases:

1. **Planning phase** — once, with a `RulePlanner`. Collects `TopLevelMatcher`s and metadata. No file context.
2. **Per-file phase** — once per file, with a `RuleExecutor`. Creates fresh `Capture` instances, builds kind-indexed handler map, fires callbacks.

This ensures:
- No shared mutable state between files — safe for parallel execution.
- The planning phase can discover files via autosearch before any per-file work begins.

`Pattern` parsing is expensive, so parsed pattern ASTs are **cached globally** (keyed by pattern string). The first call parses; subsequent calls reuse the cache.

```go
// Internally, Pattern caches the parsed AST
func Pattern(pat string, matchers ...Matcher) TopLevelMatcher {
    // Looks up or parses the pattern (cached)
    // Returns a matcher tree referencing the cached parse + the provided child matchers
}
```

## On() Requirements

`On()` requires a `TopLevelMatcher` — a matcher implementing `Matcher`, `Indexable`, and `Searchable` (see [matcher.md](matcher.md)). This ensures every handler participates in both kind-indexed dispatch and autosearch file scoping.

```go
// Rule interface method
On(m TopLevelMatcher, fn func(ctx *RuleContext))
```

Matchers with nothing to search for still implement `Searchable` — they return the `Unbounded` sentinel from `PendingQuery()` rather than being unrepresentable. Whether `Unbounded` is acceptable is the owning rule's call via `RequireExplicitFiles()`; see [rule.md](rule.md) — "File Requirements" and [file-scoping.md](file-scoping.md).
