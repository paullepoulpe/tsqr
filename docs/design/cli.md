# CLI Helpers

The `tsqr/cli` package provides opt-in scaffolding for building command-line tools on top of tsqr. It is orthogonal to the rule-authoring API in `tsqr/` and the orchestration API in `tsqr/runner/` — users who want full control implement their own `ResultCollector`; users who want something that just works call `cli.Main`.

Every CLI built on tsqr wants the same set of things (pretty diagnostics, JSON / SARIF output, progress bar, error-log separation, exit codes). Shipping scaffolding keeps those concerns centralized rather than reinvented in each consumer, and safety-web itself is expected to use `cli.Main` as its entry point rather than rolling its own.

## Package location

`tsqr/cli/` in the core tsqr repo. Not a separate module — a subpackage. Consumers opt in by importing it explicitly; the core rule-authoring API in `tsqr/` has no transitive dependency on `cli/`.

## Layers

Three independently-usable layers. A custom CLI can cherry-pick just the layer it needs.

### 1. Output formatters

Built-in `runner.ResultCollector` implementations that format `FileResult`s:

```go
func NewTextFormatter(w io.Writer) runner.ResultCollector    // human-readable (testing.md format)
func NewJSONFormatter(w io.Writer) runner.ResultCollector    // streaming NDJSON, one object per file
func NewSARIFFormatter(w io.Writer) runner.ResultCollector   // SARIF v2.1.0

func Multi(collectors ...runner.ResultCollector) runner.ResultCollector
```

- `Multi` composes collectors; each `OnFileResult` is forwarded to every child.
- All formatters are thread-safe (required by `ResultCollector`'s contract; see [runner.md](runner.md)).
- The JSON schema is stable and versioned — machine-consumed output is a public contract.
- Confidence renders uniformly: low-confidence diagnostics print as `warning[rule]` in `text`, carry `"lowConfidence": true` in `json`, and map to `level: "warning"` in `sarif`. High-confidence diagnostics are errors.

### 2. Progress reporting

```go
func NewProgress(inner runner.ResultCollector) runner.ResultCollector
```

Wraps a collector and prints a progress bar to stderr as files are processed. Needs to know the total file count up front — satisfied via an optional interface the runner calls after the planning phase:

```go
// Implemented by collectors that want a heads-up on total work.
// The runner calls this once, after planning completes and before
// per-file processing starts.
type PlanAware interface {
    OnPlanComplete(totalFiles int)
}
```

`Progress` implements `PlanAware`. Third-party collectors that also care about total work can implement it and get the same notification.

Progress bar output is suppressed when stderr is not a TTY (detected via `isatty`). Diagnostics continue to flow to the inner collector regardless.

### 3. `cli.Main`

```go
func Main(rules []tsqr.RuleFunc, args []string) int
```

Convenience entry point. Parses standard flags, builds a `Runner`, wires collectors per the flag values, runs, returns an exit code. A typical CLI binary becomes:

```go
package main

import (
    "os"

    "github.com/.../tsqr/cli"
    "github.com/.../myrules"
)

func main() {
    os.Exit(cli.Main(myrules.All, os.Args[1:]))
}
```

## Standard flags

`cli.Main` registers the standard flag set. Shape mirrors safety-web's CLI so the two stay consistent:

| Flag | Meaning |
|---|---|
| `--tsconfig PATH` (repeatable) | Forwarded to `runner.RunOptions.TsconfigPaths`. |
| `--format FORMAT` | `text` (default), `json`, `sarif`. |
| `--silent-untyped` | Suppress `Always`-rule skip notices. |
| `--ignore-low-confidence` | Drop low-confidence diagnostics from output and exit-code computation. |
| `--error-log PATH` | Redirect `FileError` entries to a file instead of stderr. |
| `--fix` | Apply canonical fixes in place (for lint-style CLIs that don't use subcommands). |
| `--no-progress` | Disable the progress bar even when stderr is a TTY. |
| `--profile` | Enable phase-level and per-rule timings in the returned `RunMetrics` (see [runner.md](runner.md)). |

Custom CLIs that want to reuse the flag set without going through `cli.Main` (e.g., tools with their own subcommand structure, like safety-web) register the standard flags on their own `flag.FlagSet`:

```go
func RegisterStandardFlags(fs *flag.FlagSet, opts *StandardOptions)
```

This lets tools combine tsqr's standard flags with their own additions while keeping flag semantics identical across all tsqr-based tools.

## Output channels

`cli.Main` configures three output channels:

| Channel | Content | Machine-consumed? |
|---|---|---|
| **stdout** | Diagnostics and replacements in the chosen `--format`. | Yes, in `json` / `sarif` modes. |
| **stderr** | Progress + human-readable summary + `FileError` entries. | No. |
| **error-log file** (optional, `--error-log PATH`) | Full `FileError` dump with stack traces from recovered panics. | Yes (line-oriented). |

The error-log separation matters for CI: tooling can consume stdout for real results, stderr for humans, and archive the error log for post-mortem on internal failures without polluting stdout.

In autosearch runs, `cli.Main` also prints one stderr warning per rule skipped due to `RequireExplicitFiles()` (from `RunMetrics.SkippedRules`; see [runner.md](runner.md) — "Skipped explicit-files-only rules").

## Exit codes

- `0` — no diagnostics; no file errors; fixes (if any) applied cleanly.
- `1` — diagnostics found (low-confidence ones count unless `--ignore-low-confidence` is set), or unapplied conflicts in `--fix` mode.
- `2` — internal failure (bad flags, unloadable tsconfig, etc.). Matches `Runner.Run`'s "fatal setup conditions" error.

## Scope for v1

**Shipped:** formatters (text / json / sarif), `Multi`, `Progress`, `Main`, `RegisterStandardFlags`, error-log separation.

**Deferred:** config file parsing (pending the safety-web integration story — see [safety-web.md](safety-web.md)), watch mode, daemon mode, rule profiling UI, interactive fix picking, shell completion generation. All additive; adding them doesn't change the existing surface.
