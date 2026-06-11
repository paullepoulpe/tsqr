# Safety-web

Safety-web is a downstream consumer of tsqr that enforces safe web APIs across TypeScript / JavaScript / Closure codebases — the successor to the `eslint-plugin-safety-web` ESLint plugin. tsqr is the system-agnostic framework; safety-web is the opinionated rule set + distribution that runs those rules against real codebases.

This doc covers how safety-web's code and releases are organized. For safety-web's IDE integration story, see [ide-integration.md](ide-integration.md).

## Repo layout

### Long-run: separate repo

Safety-web lives in its own repository, consuming tsqr as a normal Go-module dependency. The split reflects the different audiences (tsqr: rule authors building custom rules; safety-web: application teams running a curated rule set), enables independent release cadences, and avoids coupling tsqr's framework versioning to safety-web's application versioning.

Like every external tsqr consumer, safety-web's `go.mod` carries the documented shim `replace` block mapping the `microsoft/typescript-go/shim/*` paths to tsqr's tagged nested shim modules — see [tsgo-integration.md](tsgo-integration.md) — "Distribution to consumers".

```
safety-web/                              # separate repository
├── go.mod                               # module github.com/.../safety-web; requires tsqr
├── cmd/safety-web/                      # CLI entry point (main package, one binary)
├── rules/                               # per-rule packages
│   ├── ban_innerhtml/
│   ├── ban_eval/
│   └── ...
├── internal/                            # shared helpers (global_bans, import_bans, etc.)
├── npm/                                 # npm distribution wrapper (see ide-integration.md)
└── testdata/                            # integration-level fixtures, if any
```

Rule-level test fixtures live next to their rule packages (`rules/<rule>/testdata/`) per [testing.md](testing.md).

### Transient: sibling module in the tsqr repo

While tsqr core is still stabilizing, safety-web lives as a sibling Go module *inside* the tsqr repo at `rules/safety_web/` with its own `go.mod`. This lets changes to the tsqr engine be validated against safety-web rules in the same PR — which is valuable while the engine's contracts are unproven.

The CLI `main` package during this period lives at `cmd/safety-web/` in the tsqr repo (still a standalone binary, still built from its own `go.mod` via the `rules/` module). Monorepo CI builds both.

The split happens once tsqr's core API is stable (targeting post-v1). Because safety-web already has its own Go module boundary, the split is mostly a `git filter-branch` + import-path rename + npm-publish pipeline setup.

## Distribution

Per [ide-integration.md](ide-integration.md), the same binary serves both CLI and LSP roles (`safety-web [args...]` for CLI use, `safety-web --lsp` for LSP over stdio). Two distribution channels:

- **npm** — primary. Platform-specific Go binaries published as optional dependencies, with a thin JS launcher in the main package detecting the platform. Pattern follows esbuild / Biome / oxlint. `npm install --save-dev @google/safety-web` (or whatever the namespace turns out to be).
- **Go install / GitHub releases** — for Go developers and non-npm workflows. `go install github.com/.../safety-web/cmd/safety-web@latest` after the split.

## Versioning

Safety-web versions independently of tsqr. The tsqr dependency is pinned in safety-web's `go.mod`; each safety-web release selects which tsqr version to consume. Breaking changes in tsqr core are absorbed by a coordinated safety-web release rather than forcing every downstream consumer to upgrade simultaneously.

## Rule authoring conventions

Safety-web rules port the rules shipped by [google/safety-web](https://github.com/google/safety-web) (which vendors tsetse's pattern engines). The tsetse approach registers handlers by **property name** first (analogous to tsqr's `NamedPropertyAccess` capability), then narrows on receiver type via name-walking (`PropertyMatcher.typeMatches`). The port keeps the same overall shape but benefits from two tsqr features tsetse doesn't have:

- **Assignability-based type checks** via tsgo's full `IsAssignableTo` rather than name-walking. Handles structural compatibility, unions, intersections, and subtyping uniformly.
- **`WhenAvailable`** type requirement — rules stay useful on files that aren't in a typed program.

### The `CouldBe` matcher

Safety-web ships a shared matcher that expresses "this node's type could be `T`," defined in `safety-web/internal/sw`:

```go
type CouldBe struct {
    TypeName string // e.g. "Element", "HTMLElement", "HTMLScriptElement"
}

func (c *CouldBe) Match(ctx tsqr.MatchContext, node *ast.Node) bool {
    target := c.resolveTarget(ctx.TypeChecker(), ctx.SourceFile())
    if target == nil {
        return true // target type not in scope — degrade to match
    }
    typ := ctx.TypeChecker().GetTypeAtLocation(node)
    return ctx.TypeChecker().IsAssignableTo(target, typ) ||
           ctx.TypeChecker().IsAssignableTo(typ, target)
}

func (c *CouldBe) resolveTarget(tc Checker, sf *ast.SourceFile) Type {
    // ResolveName walks global scope when excludeGlobals=false, so DOM
    // types from lib.dom.d.ts resolve naturally. A locally-declared
    // `class Element { ... }` shadows the global — correct behavior
    // for the matcher, since the user's own Element is what they meant.
    sym := tc.ResolveName(sf, c.TypeName, SymbolFlagsType, false)
    if sym == nil {
        return nil
    }
    return tc.GetDeclaredTypeOfSymbol(sym)
}
```

**Why `||` (bidirectional)**: when the receiver is a subtype (`HTMLElement` vs `Element`), only one direction of `IsAssignableTo` holds; `||` catches that. When the receiver is `any` (unresolvable — untyped file, isolated checker gives up), both directions trivially succeed and the matcher matches. This is the graceful-degradation behavior we want — TypeScript's own handling of `any` does the work, no explicit "WhenUnknown" knob needed.

**Degradation paths**:
- **Target type not in scope** (`ResolveName` returns `nil`) → matcher matches. Happens when the project doesn't include `lib.dom.d.ts` (Node-only projects running DOM rules). Pattern-only matching is the safe default.
- **Receiver type is `any`** → both directions of `IsAssignableTo` trivially true → matcher matches. Happens on files not covered by a typed program.

**Memoization**: `CouldBe` caches the resolved `Type` per checker pointer (`map[Checker]Type` behind a mutex). Re-matches on the same file hit the cache; a new file with a new checker re-resolves. Skip caching for v1 unless `RunMetrics.Profile` reveals it matters.

### The `GlobalRef` matcher

Global-API bans (`eval`, `Function`, `Worker`, `setTimeout`, …) must match references to the *global*, not just the name. A bare `Pattern("eval(%e)")` both over-matches (a locally declared `eval` function) and under-matches (`window.eval(x)`, `globalThis.eval(x)`). `safety-web/internal/sw` ships a matcher that applies `Import`'s treatment of reference forms to globals:

```go
type GlobalRef struct {
    Name string // e.g. "eval", "Worker", "setTimeout"
}
```

`GlobalRef` matches:

- a bare identifier `Name` whose symbol scope-resolves to a global / ambient declaration — file-local shadows don't fire;
- a property access `<base>.Name` where `<base>` is `window`, `globalThis`, or `self` and itself resolves globally.

It implements `NamedIdentifier` / `NamedPropertyAccess` (dispatch keyed on `Name`) and produces `TextQuery{Substrings: [Name]}` for file scoping. On degraded checkers, single-file scope resolution still works (local declarations are visible to the isolated checker); when resolution is inconclusive the matcher matches — the same conservative degradation as `CouldBe`.

Used as the callee matcher in a pattern: `tsqr.Pattern("%e(%e)", &sw.GlobalRef{Name: "eval"}, args)`.

### Pattern-expansion helpers

Patterns match exactly what they spell — `?.` is significant, and `=` / `+=` / `||=` are distinct operators (see [pattern-dsl.md](pattern-dsl.md) — "Structural Matching"). Sink rules, however, must cover every equivalent form: `doc.write(x)`, `doc?.write(x)`, `el.innerHTML += x`, and `el.innerHTML ||= x` all reach the same sink. Rather than making one pattern silently match several shapes, `sw` ships helpers that register the explicit variants:

```go
// Registers fn for every chain form of the call:
//   %e.<name>(%e)   %e?.<name>(%e)   %e.<name>?.(%e)   %e?.<name>?.(%e)
func OnPropertyCall(r tsqr.Rule, name string, recv, args tsqr.Matcher, fn func(*tsqr.RuleContext))

// Registers fn for every assignment form that can write a string:
//   %e.<name> = %e    += %e    ||= %e    &&= %e    ??= %e
func OnPropertyWrite(r tsqr.Rule, name string, recv, value tsqr.Matcher, fn func(*tsqr.RuleContext))
```

Every variant is a real, individually-written pattern under the hood — the helpers are mechanical expansion, not a change to matching semantics. Sharing the same `recv` / `value` captures across all registered variants is sound per [matcher.md](matcher.md) — "Binding contract": each successful match rebinds, and the callback reads only what its own pattern bound.

Rule bodies stay one declaration per sink:

```go
receiver := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
value := &tsqr.Capture{}
sw.OnPropertyWrite(r, "innerHTML", receiver, value, func(ctx *tsqr.RuleContext) { ... })
```

### Rule shape

Rules combine `Capture.Constraint` (see [matcher.md](matcher.md)) with `CouldBe` to express "capture this receiver, but only if it could be an `Element`":

```go
func BanInnerHTMLAssignments(r tsqr.Rule) {
    r.SetName("ban-innerhtml-assignments")
    r.RequireTypes(tsqr.WhenAvailable)

    receiver := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
    value    := &tsqr.Capture{}

    r.On(
        tsqr.Pattern("%e.innerHTML = %e", receiver, value),
        func(ctx *tsqr.RuleContext) {
            ctx.Report(
                ctx.Node(),
                "innerHTML assignment on Element is an XSS risk; use a sanitizer or TrustedHTML.",
                nil, // fix TBD; see "Writing better fixers" TODO
            )
        },
    )
}
```

### Type requirement convention

All safety-web rules that use a type check declare `RequireTypes(tsqr.WhenAvailable)` and report **confidence** according to which checker they got:

- On typed files: full-program checker resolves DOM types, `CouldBe` enforces the banned-receiver-type condition precisely. Findings go through `ctx.Report` — high confidence, eligible to carry a canonical fix.
- On untyped files: isolated checker returns `any` for cross-file types, `CouldBe` degrades to match, and the rule fires by pattern alone. Findings go through `ctx.ReportLowConfidence` — rendered as warnings, never auto-fixed, filterable via `--ignore-low-confidence`.

Skipping degraded files entirely (`RequireTypes(Always)`) was considered for the noisy sinks and rejected: a finding on an untyped file is still a finding — the right response is to lower its confidence, not to hide it.

Confidence matters most for sinks whose property names are generic — `.src` (every image), `.write` (every stream), `.register` (every router), `.appendChild`, `.data`, `.text` / `.textContent`. Pattern-only matches on those names are mostly false positives, and one of them (`ban-script-content-assignments` on `.textContent`) would otherwise flag the very rewrite the innerHTML fixer produces. As low-confidence warnings they stay visible without polluting the error stream, and typed runs (`--tsconfig`) eliminate them entirely.

Rules with no type dependency (e.g., `ban-eval-calls`, `ban-function-calls` on the literal `Function` constructor) use `RequireTypes(tsqr.Never)`, run everywhere without checker involvement, and always report high confidence.

The per-sink fix helpers encapsulate the branch so rule bodies stay one-liners:

```go
if ctx.HasFullTypes() {
    ctx.Report(ctx.Node(), msg, fix, suggestions...)
} else {
    ctx.ReportLowConfidence(ctx.Node(), msg, suggestions...)
}
```

### Shim additions

The `CouldBe` implementation relies on three checker methods that tsgo keeps under `internal/`:

- `ResolveName(location, name, meaning, excludeGlobals)` — resolves a name in scope, optionally including globals.
- `GetDeclaredTypeOfSymbol(symbol)` — gets the type declared by a symbol.
- `IsAssignableTo(source, target)` — tsgo's assignability check.

These are added to tsqr's shim layer via `//go:linkname` per the pattern in [tsgo-integration.md](tsgo-integration.md) — purely additive, same mechanism already used for other checker operations.

## Fixer conventions

Safety-web fixers aim for **secure by construction**, not "applyable and reviewed later." The tool never suggests `htmlSafeByReview` or any other human-review wrapper — those are escape hatches, and training developers to reach for them defeats the purpose. Every fix and every suggestion either makes the code safe by its shape, or isn't offered.

### Canonical Fix vs Suggestions

A diagnostic may carry at most **one canonical `Fix`** (auto-applied by `safety-web fix` and in `--fix` mode) and any number of labeled **`Suggestion`s** (surfaced as LSP code actions, never auto-applied; see [rule.md](rule.md) on `Report(node, msg, fix, suggestions...)`).

The canonical `Fix` is produced **only** when the rule can prove the transformation is safe without human intervention. Concretely: when the assigned value is a **plain-text literal** (a string or no-interpolation template literal containing no HTML special characters `<`, `>`, `&`, `'`, `"`). In that case the rewrite to the text-safe equivalent is guaranteed behaviorally identical because there's nothing for the HTML parser to misinterpret. Empty literals (`''`, `""`, `` `` ``) are a subset of this case.

For every other value shape, there is no canonical `Fix`. Suggestions offer secure-by-construction alternatives that the developer picks among:

- **`textContent = value`** — discards HTML; correct when HTML was a mistake.
- **`htmlEscape(value)`** — renders user content as visible, escaped text.
- **`sanitizeHtml(value)`** — sanitizes untrusted HTML content through safevalues' sanitizer.

Each rule picks the subset that makes sense for its banned sink (e.g., `eval` / `Function()` rules typically have no meaningful secure alternative and are diagnostic-only).

### Why no "already-safe type" case

In principle, a value already typed as `SafeHtml` / `TrustedHTML` would qualify for canonical-fix status. In practice, such code doesn't compile — `SafeHtml` isn't assignable to `string`, and `innerHTML` expects a string — so the diagnostic never fires. No need to handle this case.

### Shared classifier

A single predicate in `safety-web/internal/classify` covers the canonical-fix gate:

```go
// IsPlainTextLiteral reports whether node is a string literal or a
// no-interpolation template literal whose content contains no HTML
// special characters (< > & ' "). Callers use this to decide whether
// a rewrite to textContent (or equivalent) is guaranteed behaviorally
// equivalent.
func IsPlainTextLiteral(node *ast.Node) bool
```

No checker involvement needed — purely AST-level. If more classification cases earn their keep later (integer literals stringifying to plain text, concat-of-literals, etc.), the predicate grows into an enum. For v1, one boolean does it.

### Shared safevalues Module / Export constants

Rule code references safevalues APIs through shared constants in `safety-web/internal/sv` — keeps every rule importing from one place, lets us update when safevalues' API evolves:

```go
var (
    SafevaluesESM = &tsqr.Module{ESM: "safevalues", Closure: "safevalues"}
    HtmlEscape    = SafevaluesESM.Export("htmlEscape")
    SanitizeHtml  = SafevaluesESM.Export("sanitizeHtml")
    ConcatHtmls   = SafevaluesESM.Export("concatHtmls")
    // ...

    SafevaluesDOM = &tsqr.Module{ESM: "safevalues/dom", Closure: "safevalues.dom"}
    SafeElement   = SafevaluesDOM.Export("safeElement")
    SafeDocument  = SafevaluesDOM.Export("safeDocument")
    SafeScript    = SafevaluesDOM.Export("safeScript")
    // ...
)
```

No `htmlSafeByReview` / `urlSafeByReview` / etc. — deliberately omitted.

### Per-sink fix helpers

Each sink category ships a fix-dispatch helper in `safety-web/internal/sw` that takes the matched nodes, consults the classifier, and returns `(canonical tsqr.Fix, suggestions []tsqr.Suggestion)`:

```go
// InnerHTMLFix dispatches the right fix shape for innerHTML-family sinks.
// receiverRepl and valueRepl are the Replacement-bearing captures from
// the rule's Pattern.
func InnerHTMLFix(
    ctx *tsqr.RuleContext,
    assignNode *ast.Node,
    valueNode *ast.Node,
    receiverRepl, valueRepl tsqr.Replacement,
) (canonical tsqr.Fix, suggestions []tsqr.Suggestion) {
    if classify.IsPlainTextLiteral(valueNode) {
        canonical = tsqr.Replace(assignNode,
            tsqr.Template("%e.textContent = %e", receiverRepl, valueRepl))
        return
    }
    return nil, []tsqr.Suggestion{
        {Label: "Use textContent (discards HTML)",
         Fix: tsqr.Replace(assignNode,
             tsqr.Template("%e.textContent = %e", receiverRepl, valueRepl))},
        {Label: "Escape HTML via htmlEscape",
         Fix: tsqr.Replace(assignNode,
             tsqr.Template("%e(%e, %e(%e))", sv.SafeElement, receiverRepl, sv.HtmlEscape, valueRepl))},
        {Label: "Sanitize via sanitizeHtml",
         Fix: tsqr.Replace(assignNode,
             tsqr.Template("%e(%e, %e(%e))", sv.SafeElement, receiverRepl, sv.SanitizeHtml, valueRepl))},
    }
}
```

Rule code becomes a one-liner:

```go
func BanInnerHTMLAssignments(r tsqr.Rule) {
    r.SetName("ban-innerhtml-assignments")
    r.RequireTypes(tsqr.WhenAvailable)

    receiver := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
    value    := &tsqr.Capture{}

    r.On(
        tsqr.Pattern("%e.innerHTML = %e", receiver, value),
        func(ctx *tsqr.RuleContext) {
            fix, suggestions := sw.InnerHTMLFix(ctx, ctx.Node(), value.Node(), receiver, value)
            ctx.Report(ctx.Node(), "innerHTML assignment on Element is an XSS risk.", fix, suggestions...)
        },
    )
}
```

Similar per-sink helpers exist for `outerHTML`, `insertAdjacentHTML`, `document.write`, `eval`, `script.src`, etc. — each encapsulates the rewrite conventions for its sink.

## Scope non-goals

Inherited from upstream (tsec) and kept deliberately out of scope:

- **Navigation sinks** — `location.href = "javascript:…"`, `window.open(url)`, anchor `href` assignments. Outside Trusted Types' coverage; a different mitigation story.
- **Element-access bypasses** — `el["innerHTML"] = x`, `window["setTimeout"](s, 0)`. These defeat upstream too; chasing them seriously would need element-access pattern forms plus constant propagation.

Either can become rules later without changing any existing rule.

## CLI shape

The CLI is **subcommand-based** — each mode has its own verb, flags, and help text. LSP is its own subcommand rather than a flag because it's a completely different protocol (JSON-RPC over stdio, not a human-facing mode).

### Subcommands

| Subcommand | Purpose |
|---|---|
| `safety-web check [files...]` | Lint. Reports diagnostics to stdout; exits non-zero if any are found. Default behavior for "just run the rules and tell me what's wrong." |
| `safety-web fix [files...]` | Apply canonical fixes in-place. `--dry-run` emits a unified diff instead of writing. |
| `safety-web lsp` | Run as an LSP server over stdio. Takes no file arguments. See [ide-integration.md](ide-integration.md). |
| `safety-web version` | Print version info (safety-web version, embedded tsqr version, git commit). |

No implicit default subcommand — `safety-web` with no verb prints a usage summary. This avoids the ambiguity of "did the user mean `check` or was it a mistake?" and makes CI logs unambiguous.

A `safety-web init` subcommand that scaffolds a config file is plausible but deferred until there's a concrete config shape worth scaffolding.

### Shared flags across subcommands

| Flag | Meaning | Applies to |
|---|---|---|
| `--tsconfig PATH` (repeatable) | Typed program(s) to load. Forwarded to `runner.RunOptions.TsconfigPaths`. | `check`, `fix`, `lsp` |
| `--format FORMAT` | Output format for diagnostics: `text` (default, human-readable), `json`, `sarif`. | `check`, `fix` (fix uses `text` unless overridden) |
| `--silent-untyped` | Suppress `Always`-rule skip notices (per [runner.md](runner.md)). | `check`, `fix` |
| `--exemptions PATH` | Exemption file; see "Suppression: the exemption file" below. | `check`, `fix`, `lsp` |
| `--ignore-low-confidence` | Drop low-confidence diagnostics from output and exit-code computation (see "Type requirement convention"). | `check`, `fix`, `lsp` |

### Exit codes

- `0` — no diagnostics, or fixes applied successfully.
- `1` — diagnostics found (`check`; low-confidence findings count unless `--ignore-low-confidence` is set); unapplied conflicts or unrecoverable fix failures (`fix`).
- `2` — internal error (bad flags, unloadable tsconfig, etc.). Matches the runner's "fatal setup conditions" return from `Runner.Run`.

### File selection

Positional arguments are explicit file paths. At least one is required in v1 — there is no implicit "run on the whole project" fallback. Glob expansion is left to the shell.

### Rules enabled in v1

**All safety-web rules are always enabled in v1.** There is no flag or config entry to disable individual rules. This keeps the CLI surface minimal while the integration story is being worked out. The escape valve for legitimate, can't-fix-now violations is the exemption file — per (rule, path), not per-rule globally — described next.

### Suppression: the exemption file

There are **no inline suppression comments** (`// safety-web-disable`-style) — deliberately. Inline disables make exemptions drive-by: they live next to the violation, accumulate invisibly, and are reviewed (if at all) by whoever happens to touch that file. Safety-web follows the tsetse-conformance model instead: exemptions are **centralized in a checked-in file** that security owners can gate via `CODEOWNERS`, making every exemption a visible, reviewable artifact with a paper trail.

`--exemptions PATH` points at a JSON file mapping rule names to path patterns:

```json
{
  "ban-innerhtml-assignments": [
    "src/legacy/editor/**",
    "src/widgets/chart.ts"
  ],
  "ban-eval-calls": ["third_party/**"]
}
```

Semantics:

- Patterns are gitignore-style globs (`**` supported), resolved **relative to the exemption file's directory** — invocation-location-independent, so CI and local runs agree.
- A diagnostic is suppressed when its rule name has a pattern matching the diagnostic's file. Suppressed diagnostics are not emitted and do not affect the exit code; `fix` does not apply fixes for suppressed diagnostics.
- Exempted files are still processed — other rules apply to them normally.
- The run summary (stderr) reports the suppressed count per rule, so exemption debt stays visible.
- An unknown rule name in the file is an error (exit 2) — catches typos, and stale entries when rules are renamed.

Implementation-wise this is a filter in front of the `ResultCollector` — no tsqr-core involvement. If other tsqr consumers want the same mechanism, it can move into `tsqr/cli` additively.

### No config file in v1

Safety-web v1 is driven entirely by CLI flags and positional arguments — no config file, no auto-discovery of project settings beyond what's passed explicitly. The goal is to keep the CLI surface minimal until we know how teams actually integrate it.

The exemption file (above) is the deliberate exception, and it is not tool configuration: it is a single-purpose allowlist passed explicitly via `--exemptions`. It doesn't select rules, set severities, or alter behavior beyond suppressing listed (rule, path) pairs.

**Why defer.** The most likely integration paths each imply a different config surface, and committing to one now risks duplicating work later:

- **Standalone binary.** Teams run safety-web directly in CI / pre-commit. This is the case where a native config file (e.g., `safety-web.json` JSONC) would eventually make sense.
- **ESLint plugin.** If safety-web ends up surfacing its rules through ESLint, ESLint's own config mechanism handles rule enable/disable, severity, per-file overrides, and `// eslint-disable`-style comment directives. Shipping our own config format in parallel would duplicate that surface and fragment user configuration.
- **Internal build integration.** Google-internal build systems may have their own preferred config format (Bazel attributes, BUILD files, etc.). Same concern — our config would compete with the existing mechanism.

Until one of these integrations is concrete enough to design against, the CLI is the supported surface and teams script around it. Whatever config mechanism v1.x adds is additive — a config file can layer on top of the existing CLI without changing flag semantics.
