# Runner

## Entry Point

The `Runner` struct is the entry point for executing rules against files.

```go
type RuleFunc func(r Rule)

type Runner struct {
    Rules     []RuleFunc
    Collector ResultCollector
}
```

The runner supports two modes of file input:

- **Explicit files**: A list of file paths to process.
- **Autosearch**: A corpus (e.g., a repository queryable via a code search / code index API). The runner uses `Searchable` matchers from the rules to discover which files in the corpus are relevant, then processes only those.

```go
func (runner *Runner) Run(opts RunOptions) error

type RunOptions struct {
    Files  []string  // Explicit file list — mutually exclusive with Corpus
    Corpus Corpus    // Code index / search API to query for file discovery
}
```

In autosearch mode, the runner collects `PendingQuery`s from all rules' `Searchable` matchers, batches them by type, executes them against the corpus, and intersects the results to determine the file set. There is no "scan all files" fallback — all matchers registered via `On()` must implement `Searchable`.

Results are streamed to the `ResultCollector` as each file is processed — the runner does not buffer all results in memory or write to disk.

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
}

type Diagnostic struct {
    File    string
    Node    *ast.Node
    Message string
    Rule    string
}
```

The collector receives raw diagnostics and replacements per file. It's up to the caller to decide what to do with them (apply replacements, print diagnostics, aggregate, etc.).

Since files are processed in parallel, `OnFileResult` may be called concurrently from multiple goroutines — the collector implementation must be safe for concurrent use.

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
- Whether any rule called `RequiresTypes()` (to determine if type-checking is needed)

### 2. File discovery

Either use the explicit file list from `RunOptions.Files`, or run autosearch:

1. Collect all `Searchable` matchers from all planners (via `On()` registrations).
2. Group their `PendingQuery` objects by Go type.
3. Merge queries within each group into a single batch.
4. Execute each merged query against the `Corpus` → file set per group.
5. Combine file sets (intersection across groups) → final file list.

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

Walk the AST once using the combined handler map:

```go
walkAST(sourceFile, func(node *ast.Node) {
    handlers, ok := combinedHandlers[node.Kind]
    if !ok {
        return
    }
    for _, h := range handlers {
        if h.matcher.Match(fileCtx, node) {
            ruleCtx := &RuleContext{fileCtx: fileCtx, node: node, rule: h.rule}
            h.callback(ruleCtx)
        }
    }
})
```

#### f. Check for conflicts

If two handlers produced replacements for the same node, report an error.

#### g. Emit results

Call `Collector.OnFileResult()` with the file's diagnostics and replacements.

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
func (r Rule) On(m TopLevelMatcher, fn func(ctx *RuleContext))
```

Matchers that cannot express a file-scoping query are intentionally disallowed in `On()`. This keeps the autosearch model sound — every registered handler contributes to narrowing the file set.
