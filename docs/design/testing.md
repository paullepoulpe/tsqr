# Testing

## Rule Testing

Rules are tested using snapshot-based testing. Each rule's fixtures live in a `testdata/` directory alongside the rule.

### Fixture format

Every fixture is a [**txtar**](https://pkg.go.dev/golang.org/x/tools/txtar) archive with a `.txtar` extension. txtar is a plain-text multi-file archive format shipped in `golang.org/x/tools/txtar` and used throughout Go's own tooling. The preamble (above the first `-- file --` marker) holds fixture-level directives; each `-- name --` block defines a virtual source file.

```
# testdata/basic.txtar

typed

-- main.ts --
import {oldLog} from './logger';
oldLog('hello');

-- logger.ts --
export function oldLog(msg: string): void {
    console.log(msg);
}
```

**Preamble directives**:

| Directive | Meaning |
|---|---|
| `typed` | The harness builds an in-memory typed program covering all virtual files in this fixture. Rules with `RequireTypes(WhenAvailable)` get the full-program checker; rules with `RequireTypes(Always)` run. Without `typed`, the fixture is untyped (isolated checker; `Always` rules are skipped and a notice is emitted). |

Additional directives (`config:`, etc.) are additive when a real rule needs them.

**Virtual file markers**: `-- <name> --` splits the content into virtual files. The virtual file name includes the extension and determines:

- Which module system the engine detects for that file (`.ts` / `.tsx` → ESM, `.js` → ESM or Closure based on content).
- How diagnostics / edits reference it in snapshots.
- Which files the typed program covers (typed fixtures pick up every virtual file automatically).

Single-file fixtures use a single block — one line of txtar overhead compared to a plain source file:

```
# testdata/simple.txtar

-- basic.ts --
import {log} from 'x';
log('hi');
```

### Snapshot format

Each fixture has optional sibling files:

```
testdata/
    basic.txtar              # input fixture
    basic.txtar.expected     # expected source after replacements
    basic.txtar.diagnostics  # expected diagnostics output
```

- **`.expected`** — a txtar archive mirroring the input's virtual-file structure, with each block holding the expected post-replacement contents. If absent, the harness asserts no replacements were produced.
- **`.diagnostics`** — plain text, formatted as below. Diagnostic locations use the virtual file name, not the fixture file name. If absent, the harness asserts no diagnostics were produced.
- If both are absent, the harness asserts the rule produced no output for the fixture.

Example `.expected`:

```
-- main.ts --
import {newLog} from './logger';
newLog('hello');

-- logger.ts --
export function newLog(msg: string): void {
    console.log(msg);
}
```

Example `.diagnostics`:

```
main.ts:2:1: error[migrate-logger]: Use newLogger instead.

  2 | oldLog('hello');
    | ^^^^^^^^^^^^^^^
```

Format: `virtual-file:line:col: error[rule-name]: message`, followed by the source line and a caret underline spanning the reported node.

Low-confidence diagnostics (from `ctx.ReportLowConfidence` — see [rule.md](rule.md)) use a `warning[rule-name]` tag instead of `error[rule-name]`, so a `WhenAvailable` rule's typed (error) and untyped (warning) branches can each be asserted in fixtures.

Skip-notices (from `Always` rules on untyped files — see [runner.md](runner.md)) appear in `.diagnostics` with a `notice[rule-name]` tag instead of `error[rule-name]`. This lets untyped fixtures assert on the skip behavior.

There is no user-configurable severity for diagnostics — the error/warning split is exactly the high/low confidence distinction, decided by the rule at report time.

### Testing typed rules

Typed-rule coverage is driven by the `typed` directive, so the same `TestRule` call exercises both typed and untyped code paths:

- **`RequireTypes(Never)`** rules: test against any fixtures, typed or not. The `typed` directive is irrelevant.
- **`RequireTypes(WhenAvailable)`** rules whose typed and untyped branches differ: write two fixtures — one with `typed`, one without — with appropriate `.expected` / `.diagnostics` for each branch. The harness does **not** auto-run a fixture in both modes; the two branches usually produce different output, and duplicated expectations aren't useful.
- **`RequireTypes(Always)`** rules: typed fixtures test real behavior; an untyped fixture can assert on the skip-notice.

**Cross-file type inference**: multi-file typed fixtures exercise types that flow across files — e.g., a function whose return type is inferred from another virtual file, or an imported interface whose members are queried via `ctx.TypeChecker()`.

### Test helper

A test helper runs a rule against all fixtures in a `testdata/` directory:

```go
func TestMigrateLogger(t *testing.T) {
    tsqr.TestRule(t, MigrateLogger, "testdata/")
}
```

`TestRule` iterates over `*.txtar` files in the directory, and for each fixture:

1. Parses preamble directives and virtual-file blocks via `txtar`.
2. If `typed` is present, synthesizes an in-memory tsconfig and builds a typed program over the virtual files.
3. Runs the rule through the standard runner pipeline (same components as a real run — no test-only code paths).
4. Collects diagnostics, replacements, and notices.
5. Formats output as txtar (for `.expected`) and plain text (for `.diagnostics`) and compares to snapshots.

Non-`.txtar` files in `testdata/` (e.g., snapshot siblings) are skipped by the fixture iteration.

### Snapshot updating

Running tests with `-update` overwrites `.expected` and `.diagnostics` files with actual output:

```bash
go test ./rules/migrate_logger/ -update
```

This makes it easy to bootstrap snapshots for new fixtures or update them after intentional changes. The harness writes txtar output with stable block ordering (preserving the input fixture's virtual-file order) so diffs stay reviewable.

## Unit Testing Internal Components

### Pattern

- Input: pattern string + source code snippet
- Assert: match/no match, correct node bindings at each placeholder position
- Small, self-contained TS/JS snippets as inline strings

### Import Matching

- Input: source file with various import styles + an `Import` matcher
- Assert: correct match/no match for identifiers and property accesses
- Cover: named, aliased, default, namespace imports, shadowed identifiers, and — for the Closure module system — module-style destructured bindings and legacy fully-qualified references.

### Replacement & Template

- Input: a `Replacement` (`Template`, `Capture`, `Import`) + a test `ReplacementContext` + a test `FragmentWriter` that records fragments in order
- Assert: correct fragment sequence, correct `EnsureImport` calls, correct final rendered text
- Pure: no AST walk, no runner — tests exercise `Reify` directly.

### Replacement Diffing

- Input: a `Fix` + original source bytes + the expected `TextEdit` list
- Assert: minimal `TextEdit`s, structural anchoring of re-emitted node fragments
- Pure function over fragment sequences; easy to test with fixture pairs.

### Import Reference Tracking & Dead Specifier Removal

- Input: full source file + a set of submitted `Fix`es
- Assert: correct classification of each reference (re-emitted / covered / untouched), correct set of dead specifiers, correct surviving imports
- Integration-level: requires parsing, import map, fragment traversal, and replacement application.

### Conflict Detection

- Input: two rules producing `TextEdit`s for overlapping spans
- Assert: conflict error reported on the post-diff `TextEdit`s (not the pre-diff replacement spans).
