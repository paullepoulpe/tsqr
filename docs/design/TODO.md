# Design TODO

Topics to discuss and document. Check off as they are resolved.

**A checked box means the design is resolved and documented — not that the implementation has caught up.** See [overview.md](overview.md) — "Status: spec vs implementation" for conformance.

## Matching
- [x] Matching imported symbols (Module/Import structs, lightweight import map)
- [x] Matching indexed symbols (IndexedMatcher returns positions via PendingQuery, uses them internally in Match())

## Performance
- [x] Indexable matcher for fast traversal (IndexableMatcher interface, Kind-indexed dispatch)
- [x] Searchable matchers / file scoping (PendingQuery, batching by type, soundness)
- [x] Runner configuration — explicit files or autosearch via corpus + Searchable matchers, no directory walking
- [x] Corpus API — providers keyed by query Go type, lazy singleton per run, configured via Runner overrides/Config, invisible to rule authors
- [x] Searchable semantics — Pattern emits an opaque composed query (literals-as-TextQuery intersected with Searchable children); pattern with no narrowing information is a startup error

## Replacement
- [x] Replacement API (Replacement interface, ReplacementContext, Template)
- [x] Replacing importable symbols & auto-import (Import as dual Matcher/Replacement, AddImport)
- [x] Auto-removal of imported symbols that were completely replaced — scope-aware reference counting during walk, dead specifier removal after replacements
- [x] Replacement diffing — automatic text-level diff to minimize TextEdits, reduces false conflicts
- [x] Import insertion formatting — `EnsureImport(module, export)` covers named imports in v1 (default/namespace deferred). Resolution reuses existing named/namespace imports (namespace returns `<ns>.<export>`, not a bare identifier), merges into an existing named clause, or appends a new `import { ... } from '...';` line after the last top-level import (or after leading directives/comments if none). Single-quote + semicolon + `{ x }` style; no sort/grouping/blank-line groups — users run a sorter if they want one.
- [x] Template output whitespace — best-effort cleanup in `Template`: dedent the template string (strip leading/trailing blank lines, remove common indent of remaining lines; no-op on single-line templates) and `strings.TrimSpace` each spliced placeholder value. No continuation re-indentation; no guarantee of well-formatted output (users run a formatter). Trim is Template-scoped; `Capture.Text()` still returns the raw `[Pos(), End())` span.
- [x] EnsureImport name collisions — default to export name; on collision, fall back to modulePrefix(module) + PascalCase(export); further collisions append numeric suffixes. UsedNames is a live per-file set of module-scope bindings plus a hardcoded list of common ECMAScript/browser/Node/worker globals.
- [x] Insert/replace ordering — all ops lower to TextEdits; conflict iff character ranges overlap after decomposition. Zero-width edits at the same offset compose; ordering among them is unspecified until a real test needs it.

## Project structure
- [x] Package layout — single module, fat root + runner separated, standard rules as separate module
- [x] Internal plumbing API — how the runner wires components together. Consolidated in `internals.md`: per-file context struct (owns parsed AST, import map, module system, checker, mutable EnsureImport memoization / import-ref tracking / submitted Fixes; implements MatchContext + ReplacementContext; one per file, no cross-goroutine sharing). Fix-to-TextEdit pipeline: parse → detect-system → build-import-map → acquire-checker → register-handlers → walk-and-submit → drain-fixes-via-Reify → classify-refs → dead-import-removal (apply-mode only) → conflict-detection → emit. Per-file rule setup is intentionally simple (no per-goroutine cache) pending benchmarks. `package-layout.md` updated for the new public types (`FragmentWriter`, `NodeSpan`, `SkipTriviaNode`) and the internal module-system types.

## Testing
- [x] Testing — snapshot-based rule testing with .expected/.diagnostics files, -update flag, TestRule helper

## Rules
- [x] Rule API (basic shape, On() semantics, conflicting replacements)
- [x] Typed vs untyped rules — RequireTypes(Never/WhenAvailable/Always), checker always instantiated, ctx.TypeChecker() always returns something (full program checker on typed files, isolated single-file checker otherwise)
- [x] Error handling — panic on construction-time programmer errors (Pattern/Template/Replace/Insert*). Runner.Run returns an error only for fatal setup conditions; per-file failures (parse errors, panics from rule callbacks or matcher Match) are recovered at the file boundary and surfaced as FileError entries on the FileResult.
- [x] Suggested fixes — Fix is a composable value constructed from free-standing factories (Replace/InsertBefore/InsertAfter/Combine/And). Applied via ctx.Apply(fix) for pure codemods, or via ctx.Report(node, msg, fix, suggestions...) for diagnostic-linked canonical fix plus labeled suggestions.
- [x] Fixed-point vs single-pass — single-pass by design (one AST walk per file, replacements applied once at the end, no re-scanning). Runner may later grow an opt-in option to iterate with a round cap if real codemods need it.

## Typed rules
- [x] Best-effort type checking and local reference resolution — WhenAvailable mode runs on every file, falls back to a single-file isolated checker on untyped files; ctx.HasFullTypes() lets rules branch on which checker they got
- [x] Writing tests for typed rules — txtar-based fixture format; preamble `typed` directive builds an in-memory typed program over all virtual files; `-- name --` blocks split virtual files; snapshots (`.txtar.expected` / `.txtar.diagnostics`) mirror the structure. Typed/untyped branches tested via two fixtures (no auto-run in both modes). `Always`-skip notices surface in `.diagnostics` with a `notice[rule]` tag.
- [x] Make safety-web rules check the types of the receiver — `Capture` gains an optional `Constraint Matcher` field (tsqr core) so a receiver capture can require "node satisfies X". safety-web ships a shared `CouldBe{TypeName}` matcher that uses tsgo's `ResolveName` to find the target type in scope, then checks bidirectional `IsAssignableTo` (`||`) against the receiver — handles subtyping, unions, structural compatibility uniformly, and degrades gracefully when either the target type isn't in scope (Node-only projects without lib.dom) or the receiver resolves to `any` (untyped file). Rules with type checks declare `RequireTypes(WhenAvailable)`; rules without (e.g., `ban-eval-calls`) stay at `Never`. Three shim additions (`ResolveName`, `GetDeclaredTypeOfSymbol`, `IsAssignableTo`) layered on tsgo's internal checker methods.

## Runner
- [x] Running based on a tsconfig — explicit TsconfigPaths []string on RunOptions; one typed program per listed tsconfig; per-file routing via the tsconfig's include set; isolated checker fallback for uncovered files; notices emitted when Always rules skip (opt-out via SilentUntyped). Orthogonal to Corpus-driven file discovery.

## Import system
- [x] Supporting other types of imports (e.g. Closure JavaScript) — `Module` is a per-system fact sheet (`ESM`, `Closure` fields); `Export(name)` assumes uniform export names. Engine factors per-system logic behind an internal `ModuleSystem` interface with `Detect` / `BuildImportMap` / `EnsureImport` / `RemoveSpecifier`; ships ESM and Closure built-ins. Matching/liveness/diff stay generic via `LocalKind` (Bound / Namespace / Qualified) on `ImportEntry`. `ModuleSystem` stays internal in v1.

## Performance
- [x] Double keyed matchers — optional NamedIdentifier / NamedPropertyAccess capability interfaces for narrow name-keyed dispatch on Identifier and PropertyAccessExpression; Pattern wraps a base type into thin outer types that implement the capability only when the root has a literal name
- [x] Benchmarks for understanding rule performance — framework-level observability shipped in `runner.md`. `Runner.Run` returns a `RunMetrics` value with always-on atomic counters (files / nodes / handlers fired / matches / fixes / edits / dead-imports / conflicts, plus per-rule counters) and opt-in `PhaseTimings` via `RunOptions.Profile` (per-phase wall clock + per-rule wall clock). pprof labels always emitted for clean external profiling. Counter list deliberately narrow — each measurement maps to a deferred design decision.

## Safety-web
- [x] How to organize the code for a separate safety-web module / CLI — see `safety-web.md`. Long-run: separate repo consuming tsqr as a Go-module dep, with a single binary serving both CLI (subcommands: `check` / `fix` / `lsp` / `version`) and LSP roles. Transient during bootstrap: sibling Go module in the tsqr repo (`rules/safety_web/` plus `cmd/safety-web/`). Distribution via npm (primary, platform-specific binaries) + Go install / GitHub releases. Independent versioning with pinned tsqr dep. v1 is CLI-only, all rules always enabled — no native config file until the integration story (standalone vs ESLint plugin vs internal build) firms up.
- [x] Writing better fixers (incl. ones importing safevalues) — secure-by-construction philosophy (never `htmlSafeByReview` or similar human-review escape hatches). Canonical `Fix` only when the rule can prove the rewrite is safe: plain-text literals (strings / no-interpolation template literals without HTML special chars) rewrite to `textContent`-equivalent. Otherwise suggestions offer secure alternatives (`textContent`, `htmlEscape`, `sanitizeHtml`, per-sink). `SafeTyped` case dropped — the code wouldn't compile. Single `classify.IsPlainTextLiteral` predicate (AST-only, no checker). Shared `sv.*` Module/Export constants for safevalues (no by-review wrappers included). Per-sink fix-dispatch helpers (`InnerHTMLFix`, etc.) let rule code stay a one-liner.
- [x] IDE integration approach — standalone LSP server built into the CLI, distributed as npm package wrapping platform-specific Go binaries, VS Code extension launches the binary

## Implementation gaps
- [x] tsgo trivia and node positions — default span is `[Pos(), End())` (leading trivia included) for `Replace`/`InsertBefore`/`Capture.Text`; `InsertAfter` at `End()` (trailing trivia owned by next token). Opt-out via `tsqr.SkipTrivia(node)` (`SkipTriviaNode` wrapper accepted by Fix factories and `FragmentWriter.WriteNode`) and `capture.SkipTrivia()` (sibling `Replacement`), which use `[getStart(), End())`.
- [x] Dead import removal — intent-based liveness via `Reify`-produced fragments: references inside re-emitted node fragments are live, references inside a `Replace` target but not re-emitted are covered. An import specifier is removed only when it had at least one reference before the run, every reference is covered, and it was not re-ensured via `EnsureImport`. Type-only imports treated uniformly. Runs only when fixes are being applied.

## Design review follow-ups (2026-06)
- [x] Shim distribution to consumers — `replace` directives don't propagate to dependents, so external modules couldn't build against tsqr. Resolved: shims published as tagged nested modules; consumers add a documented `replace` block mapping the `microsoft/typescript-go/shim/*` paths to tsqr's nested modules, versioned in lockstep. See tsgo-integration.md — "Distribution to consumers".
- [x] Suppression — centralized exemption file (tsetse-conformance style), no inline disable comments by design. `--exemptions PATH`, JSON of rule → gitignore-style globs resolved relative to the file; suppressed counts in the run summary; unknown rule names are errors. See safety-web.md — "Suppression: the exemption file".
- [x] Capture binding contract — doc-only contract: values meaningful only inside a callback whose own matcher bound them; partial-match staleness acknowledged (no rollback); sharing across `On()` registrations allowed; same capture twice in one pattern is last-write-wins (no back-references). See matcher.md — "Binding contract".
- [x] Same-offset insert ordering — pinned to submission order (walk order, then registration order), making the per-file determinism guarantee unconditional. See replacement.md — "Conflict detection".
- [x] Conflict model unified — stale "two handlers replacing the same node is an error" wording in rule.md / runner.md replaced by the TextEdit-overlap model from replacement.md.
- [x] EnsureImport splice-site shadowing — documented as a known v1 limitation (spliced name can bind to an inner-scope shadow at the splice site), with the `ResolveName`-at-splice-position check sketched as the future fix. See replacement.md — "UsedNames".
- [x] LSP typed analysis — `lsp` takes the same `--tsconfig` flags as `check`/`fix`; per-file routing identical to the runner; degraded (pattern-only) mode without tsconfigs documented honestly; v1 program freshness is a startup snapshot. See ide-integration.md.
- [x] Structural-match contract — matching defined as kind equality + significant scalar/token data + pairwise children; v1 coverage status and generic-fallback caveat documented. See pattern-dsl.md — "Structural Matching".
- [x] Import.PendingQuery specified — `TextQuery` over the Module's non-empty system identifiers, with the soundness argument. See import-matching.md — "File Scoping".
- [x] Spec-vs-implementation status — conformance table added to overview.md; TODO checkmarks clarified to mean design-resolved, not implemented.
- [x] Explicit-files-only rules — `RequireExplicitFiles()` rule declaration mirroring `RequireTypes`: no effect with explicit `Files`; in autosearch runs the whole rule is skipped with a warning (`RunMetrics.SkippedRules` + stderr line from `cli.Main`); an unboundable matcher in an *undeclared* rule stays a fatal planning error. `Pattern` with no narrowing constructs fine and returns the `Unbounded` sentinel `PendingQuery`; the consequence is decided at planning time, not construction time. Whole-rule granularity (mixed rules split in two). See rule.md "File Requirements", file-scoping.md, runner.md.

## Safety-web rules review follow-ups (2026-06)
- [x] Degraded-mode reporting — confidence on diagnostics instead of skipping: `ctx.ReportLowConfidence(node, msg, suggestions...)` (no canonical fix by signature), `Diagnostic.LowConfidence`, rendered as `warning[rule]` in text / `level: "warning"` in SARIF / `DiagnosticSeverity.Warning` in LSP, `--ignore-low-confidence` flag for output and exit code. Safety-web convention: type-aware rules stay `WhenAvailable`; high confidence on typed files, low on degraded ones. `RequireTypes(Always)` tiering for noisy sinks considered and rejected — report with low confidence rather than hide. See rule.md, safety-web.md, cli.md, testing.md, ide-integration.md.
- [x] Pattern explicitness + expansion helpers — patterns match exactly what they spell (`?.` and assignment operators significant; no implicit equivalences). Equivalent sink forms are covered by registering explicit variants via `sw.OnPropertyCall` (chain forms) / `sw.OnPropertyWrite` (`=`, `+=`, `||=`, `&&=`, `??=`). Capture sharing across variants is sound per the binding contract. See pattern-dsl.md, safety-web.md.
- [x] `GlobalRef` matcher — `sw.GlobalRef{Name}` matches references to a global (bare identifier scope-resolved to global/ambient declaration; `window`/`globalThis`/`self` property forms), with name-keyed dispatch and `TextQuery` scoping. Fixes shadowing false positives and `window.`-prefixed misses across the global-ban rules. See safety-web.md.
- [x] Variadic minimum — a trailing `VariadicMatcher` matches **zero or more** remaining siblings; "at least one" is a plain capture before the variadic. Collapses double registrations (execCommand). See pattern-dsl.md.
- [x] Name-keyed dispatch for `CallExpression` callees / assignment LHS — **rejected** for now; kind-only dispatch stands. Revisit only if `RunMetrics` (`HandlersFired` vs `MatchesProduced`, `PhaseTimings.Walk`) shows real cost on the safety-web rule set.
- [x] Scope non-goals recorded — navigation sinks and element-access bypasses out of scope, matching upstream tsec. See safety-web.md.
- [ ] Safety-web implementation fixes (code, pending):
  - `BanLegacyConversions` module path is `safevalues/unsafe/reviewed` (copy-paste from the reviewed rule) — should be `safevalues/restricted/legacy`, with `safevalues/restricted/reviewed` for the reviewed rule; ban the deprecated `safevalues/unsafe/*` paths alongside, and fill `Closure` namespaces once `Module{ESM, Closure}` lands.
  - Import bans should bind `r.On(imp, …)` on *references*, not wrap in a call pattern — catches `const f = legacyUnsafeHtml` and is simpler.
  - `execCommand`: compare `insertHTML` case-insensitively (command names are case-insensitive in browsers) and flag non-literal command arguments (can't be proven safe).
  - `setAttribute`: lowercase attribute names before the sensitive-list check, flag non-literal attribute names, and sync the list with tsec's (verify `setAttributeNode`/`setAttributeNodeNS` coverage).
  - Property-write rules: cover `+=` / `||=` / `&&=` / `??=` via `sw.OnPropertyWrite`.
  - `ban-window-stringfunctiondef`: typed check "first arg not assignable to `Function`" with the literal-string check kept as the untyped-safe fallback.
  - Global-ban rules: adopt `sw.GlobalRef` (shadowing / `window.`-prefix correctness).
  - innerHTML fixer literal gate checks `<>&` only — align with the spec'd `IsPlainTextLiteral` set (`< > & ' "`).
  - Add receiver/argument `CouldBe` constraints + confidence reporting to all type-relevant rules per the conventions above.
