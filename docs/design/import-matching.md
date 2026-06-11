# Import Matching

## Problem

In real linting/refactoring, you need to match a specific *imported symbol* — not just any variable with a particular name. The same symbol can appear under different local names depending on how it was imported, and on which module system a file uses:

```ts
// ESM / TypeScript
import { log } from "old-logger";           // direct
import { log as oldLog } from "old-logger"; // aliased
import oldLogger from "old-logger";          // default
import * as logger from "old-logger";        // namespace → logger.log()
```

```js
// Closure JavaScript — module style
goog.module('my.feature');
const {log} = goog.require('my.old.logger');

// Closure JavaScript — legacy
goog.provide('my.feature');
goog.require('my.old.logger');
my.old.logger.log('hello');  // fully-qualified reference
```

tsqr is designed so the same rule can match across all of these. The rule author writes one `Module` value listing the module's identifier in each system it exists in, and the engine detects the system per file and dispatches accordingly. See "Multi-system support" below.

## API

### Module

A `Module` represents an importable symbol source. It is a **fact sheet** — it lists the identifiers the module is known by in each module system tsqr supports. Individual exports are derived from it:

```go
oldLogger := &tsqr.Module{
    ESM:     "old-logger",      // path used in ESM/TS import declarations
    Closure: "my.old.logger",   // namespace used with goog.require
}

log  := oldLogger.Export("log")
warn := oldLogger.Export("warn")
def  := oldLogger.Default()
```

Each `.Export()` / `.Default()` returns an `*Import`, which is a `Matcher`.

Per-system fields are independently optional. A module that exists only in ESM leaves `Closure` empty, and vice versa; an `Import` against such a module produces no matches in files of the other system (the engine detects the file's system and consults only the relevant field).

Export names are assumed uniform across systems — `Export("log")` matches the `log` export whether the file imports it via ESM or Closure. If a module genuinely exposes the same conceptual symbol under different export names in different systems, the rule author models it as two separate `Module` values.

### Import

```go
type Import struct {
    Module *Module
    Export string  // export name, or "default"
}
```

`Import` implements `Matcher`. It matches any AST node that is a reference to this specific module export, regardless of how it was imported locally.

## How Matching Works

### Import map

Before running matchers on a file, the engine scans the file's imports and builds an import map. Each entry captures enough information for generic matching and removal, regardless of which module system the file uses:

```go
type LocalKind int
const (
    BoundImport     LocalKind = iota // reference is the LocalNode identifier itself
    NamespaceImport                  // reference is a PropertyAccess whose LHS is LocalNode
    QualifiedImport                  // reference is a deep PropertyAccess whose prefix matches LocalPath
)

type ImportEntry struct {
    ModulePath string    // system-specific module identifier (ESM path or Closure namespace)
    ExportName string    // export name, or "default"
    LocalKind  LocalKind
    LocalNode  *ast.Node // binding identifier (Bound/Namespace) or chain head (Qualified)
    LocalPath  []string  // Qualified only: the fully-qualified prefix, e.g. ["my","old","logger"]
    DeclSpan   NodeSpan  // the specifier/declaration span, used for removal
}
```

Example entries for the same module under different import styles:

```
ESM:     import { log } from 'old-logger';
→ {ModulePath: "old-logger", ExportName: "log", LocalKind: Bound, LocalNode: <log>}

ESM:     import { log as oldLog } from 'old-logger';
→ {ModulePath: "old-logger", ExportName: "log", LocalKind: Bound, LocalNode: <oldLog>}

ESM:     import * as logger from 'old-logger';
→ {ModulePath: "old-logger", ExportName: "*", LocalKind: Namespace, LocalNode: <logger>}

Closure module: const {log} = goog.require('my.old.logger');
→ {ModulePath: "my.old.logger", ExportName: "log", LocalKind: Bound, LocalNode: <log>}

Closure legacy: goog.require('my.old.logger'); ... my.old.logger.log(msg);
→ {ModulePath: "my.old.logger", ExportName: "*", LocalKind: Qualified,
   LocalNode: <my>, LocalPath: ["my","old","logger"]}
```

Storing the declaration node (and, for Qualified imports, the path prefix) enables scope-aware reference tracking across all supported systems without per-system matcher code.

### Import.Match(ctx, node)

The `MatchContext` (see [matcher.md](matcher.md)) provides the import map, which already resolves to the system-appropriate `ModulePath` for this file. `Import.Match` dispatches on `LocalKind`:

- **Bound**: `node` is an Identifier whose scope-resolved symbol matches `entry.LocalNode`.
- **Namespace**: `node` is a `PropertyAccess(a, b)` where `a` scope-resolves to `entry.LocalNode` and `b.Text() == imp.Export`.
- **Qualified**: `node` is a `PropertyAccess` whose property-chain prefix equals `entry.LocalPath` (with the chain's head scope-resolving to `entry.LocalNode`) and whose trailing property equals `imp.Export`.

This handles every supported import style automatically — the rule author writes one `Import` matcher and it matches regardless of system or style.

### Namespace imports

Namespace imports (`import * as foo from '...'`, `const foo = goog.require('...')` at module level with no destructuring) are modeled as a single `NamespaceImport` entry. They differ from bound imports in two ways:

- **Matching**: References appear as property accesses (`foo.bar`), not bare identifiers, as captured by the `NamespaceImport` dispatch above.
- **Reference tracking**: References to the namespace binding `foo` are tracked as a whole — any use of `foo` counts (property access, passed as argument, assigned to variable, etc.). The import is dead only if `foo` has zero surviving references. This is conservative: we don't try to track which individual exports are used through the namespace, just whether the namespace binding is still referenced anywhere.

## Multi-system support

tsqr's engine supports multiple module systems in the same run, with automatic per-file detection. The rule-author API is uniform — `Pattern`, `Template`, `Capture`, `Import`, and `EnsureImport` never mention a module system.

### The ModuleSystem interface (internal, v1)

Per-system logic factors into a small interface used internally by the engine:

```go
type ModuleSystem interface {
    // Does this source file use this system? Called once per file.
    Detect(sourceFile *ast.SourceFile) bool

    // Walk the file's imports and produce entries.
    BuildImportMap(sourceFile *ast.SourceFile) []ImportEntry

    // Add or reuse an import. Returns the local reference text to splice,
    // plus any TextEdits needed to add the import.
    EnsureImport(ctx EmitContext, modulePath, export string) (localRef string, edits []TextEdit)

    // Produce TextEdits to remove a dead specifier or declaration.
    RemoveSpecifier(entry *ImportEntry) []TextEdit
}
```

Two built-in implementations ship in tsqr core:

- **`esmSystem`** — handles `.ts`, `.tsx`, and ESM `.js`. Detects via file extension plus the absence of top-level Closure markers. Scans `ImportDeclaration` nodes. Emits `import { x } from 'path';` per the rules in [replacement.md](replacement.md).
- **`closureSystem`** — handles Closure JavaScript. Detects via top-level `goog.module(...)` / `goog.provide(...)` / `goog.require(...)` calls. Scans `goog.require` / `goog.requireType` calls and the `goog.module`/`goog.provide` header. Emits `const x = goog.require('ns');` for module-style files and `goog.require('ns');` for legacy files.

Per file, the engine asks each registered system's `Detect` in order; the first match wins, and all subsequent import map / emission / removal logic for that file delegates to the chosen system.

### Module-field selection

An `Import` matching against a file uses `Module.ESM` when the file was detected as ESM, `Module.Closure` when it was detected as Closure. If the relevant field is empty, the matcher produces no matches in that file.

### EnsureImport

`ctx.EnsureImport(modulePath, export)` stays as a single entry point on `ReplacementContext`. Internally it routes to the active system's `EnsureImport`. `Import.Reify` passes `imp.Module.pathFor(system)` and `imp.Export`, so rule code is the same across systems.

### Status

`ModuleSystem` is **internal in v1** — tsqr ships with ESM and Closure built in, and the interface is not part of the public API. This keeps the extensibility story honest: we aren't promising "bring your own module system" until real demand shows up. Promoting the interface later is purely additive.

The interface deliberately does *not* parameterize on reference kinds — the three `LocalKind` variants above (Bound / Namespace / Qualified) cover every real system we're aware of. A system with wildly different reference forms would require adding a new `LocalKind`, i.e., engine work rather than a drop-in plug-in.

## Usage with Pattern

`Import` is a `Matcher`, so it can be used as a placeholder binding inside `Pattern`:

```go
oldLogger := &tsqr.Module{ESM: "old-logger", Closure: "my.old.logger"}
log := oldLogger.Export("log")
msg := &tsqr.Capture{}

r.On(tsqr.Pattern("%e(%e)", log, msg), func(ctx *tsqr.RuleContext) {
    ctx.Report(ctx.Node(), "Use newLogger.log instead.")
})
```

This matches any of:

- `log(msg)` (ESM direct / Closure module-style destructured import)
- `oldLog(msg)` (ESM aliased import)
- `logger.log(msg)` (ESM namespace import, or Closure module-style with single binding)
- `my.old.logger.log(msg)` (Closure legacy fully-qualified reference)

## File Scoping

`Import` implements `Searchable` (it is a `TopLevelMatcher`). Its `PendingQuery` is a `TextQuery` over the module's system identifiers — every non-empty field on the `Module`:

```go
// Module{ESM: "old-logger", Closure: "my.old.logger"}
// → TextQuery{Substrings: ["old-logger", "my.old.logger"]}
```

This is a sound over-approximation for every supported reference style: matching requires the file to import the module, and importing requires the module identifier to appear literally in the source — as the string literal in an ESM `import ... from 'old-logger'`, as the argument of a `goog.require('my.old.logger')`, or as the fully-qualified prefix of a Closure legacy reference. Module specifiers in static import declarations cannot be computed, so substring search cannot miss a file that could match. (Exotic escape sequences inside specifier strings could in principle defeat a byte-level grep; we treat those as outside the supported envelope.)

When an `Import` is used as a placeholder inside a `Pattern`, the pattern's composed query intersects this `TextQuery` with the pattern's own literals, per [file-scoping.md](file-scoping.md).

## Import Reference Tracking

The engine tracks references to imported symbols during the AST walk to support automatic removal of dead import specifiers after replacements.

### How it works

During the single AST walk, the engine piggybacks reference counting:

1. **Fast name check**: For each identifier node, check if `node.Text()` matches any key in the import map. If no match → skip (common case, very cheap).

2. **Scope-aware resolution**: If the name matches, use tsgo's binder/scope analysis to check whether the identifier resolves to the import declaration node stored in `ImportEntry.LocalNode`. This correctly handles shadowing:

    ```ts
    import { log } from "logger";

    function foo(log: string) {  // shadows the import
        log("hello");  // parameter, NOT counted as import reference
    }

    log("world");  // import reference, counted
    ```

3. **Record the reference**: If the identifier resolves to the import declaration, record `importRefs[symbol] = append(importRefs[symbol], node)`.

### Scope resolution internals

The engine uses the tsgo checker for scope resolution — `checker.GetSymbolAtLocation(node)` answers "which declaration does this identifier refer to." A per-file checker is always instantiated, regardless of whether any rule called `RequireTypes`. When the file is in a typed program, the checker is the full program checker; otherwise it's a single-file isolated checker that still resolves scopes correctly but returns loose types.

The engine's scope queries don't need type inference — they only need symbol resolution — so the isolated checker suffices for import reference tracking and `EnsureImport` collision detection on untyped files. Rules requesting `WhenAvailable` or `Always` get the richer checker for type queries; rules without that requirement still benefit from the engine's scope-aware analyses because the checker is always present internally.

### Dead specifier removal

After the walk, the engine determines which import specifiers are dead. The model is **intent-based**, driven by the fragment sequence produced by each submitted `Fix` (see [replacement.md](replacement.md) — `Reify` / `FragmentWriter`).

#### Liveness classification

For each reference to an imported symbol, the engine classifies it into one of three states:

- **Re-emitted (live).** The reference node lies inside a subtree re-emitted by some `Fix`'s fragments — i.e., inside the span of a node fragment written via `FragmentWriter.WriteNode` by any `Reify` call in the run (including nested ones through `Template`). A `Capture` used as a `Replacement`, or any custom `Replacement` that forwards to one, falls in this bucket. The bytes genuinely appear in the post-replacement output, so the import is still needed.
- **Covered (dead-candidate).** The reference node lies inside the span of a `Replace` target but is *not* inside any re-emitted fragment. The rule's replacement overwrites these bytes with authored text that does not re-emit the reference.
- **Untouched (live).** The reference node lies outside every `Replace` target span.

Parallel to reference classification, the engine tracks whether each import was **re-ensured** in this run — i.e., some `Reify` call invoked `ctx.EnsureImport` for that `(module, export)` pair. A re-ensured import is always live regardless of its original references' classifications, because new output depends on the binding.

#### Removal rule

An import specifier is eligible for removal only when **all** of the following hold:

1. The specifier had **at least one reference** in the file before this run. Imports that were already unused prior to any rule firing are left alone — tsqr does not double as an unused-imports linter. Users who want that should run a dedicated tool.
2. **Every** reference to the specifier is classified as **covered** — none are re-emitted, none are untouched.
3. The specifier was **not re-ensured** via `EnsureImport` in this run.

When all three hold, the specifier is removed. If every specifier in a declaration is removed, the entire declaration is removed — **unless** the import has no specifiers (side-effect import like `import "polyfill"`), which is always preserved.

For namespace imports, the specifier is the entire `* as foo` binding. The reference-tracking unit is any use of the identifier `foo` (property access, passed as value, assigned, etc.), not individual property accesses. Removal follows the same three conditions applied to the namespace binding as a whole.

**Type-only imports** (`import type { Foo } from 'x'` declarations and individual `type` specifiers inside a mixed clause) are treated uniformly with value imports. The liveness classification and removal rule apply identically; the only distinction is in how references are reached by the AST walk (type-position identifiers: annotations, `extends` / `implements` clauses, generic arguments, `typeof` queries, `as` casts). The walk visits those positions, and the binder resolves their identifiers to import declarations the same way it resolves value-position references.

#### When removal runs

Dead-import removal is a post-processing step over the `TextEdit`s produced by submitted `Fix`es. It runs **only when fixes are being applied** — i.e., in apply / `--fix` mode, or anywhere `ctx.Apply` output is materialized into the file. In pure lint mode, where diagnostics are reported but canonical fixes are not applied, dead-import removal does not run: no fixes are materialized, so there are no `Replace` spans to classify references against.

This also means dead-import edits ride alongside the fixes that created them and are subject to the same conflict detection (see [replacement.md](replacement.md) — "Conflict detection"). A dead-import removal edit overlapping a rule-authored edit is reported as a conflict, not silently dropped.

#### Why this shape

- Anchoring liveness to re-emitted fragments rather than to the character-diffing output makes correctness a property of the rule author's stated intent (what did they capture and splice?) rather than the diff algorithm's choices.
- Scoping to "last reference killed in this run" keeps tsqr's edits minimal and predictable — a rule that touches one file doesn't silently rewrite unrelated import lines whose references happened to be dead already.
- Gating on fix application keeps lint-only runs free of phantom edits; dead-removal is an artifact of rewriting, not of inspection.

## Implementation Notes

- Import resolution is **lightweight**: scan import declarations, build a local binding map.
- Scope resolution uses tsgo's binder, which is lighter than the full type checker — it does name resolution without type inference.
- The fast name check (step 1) ensures scope analysis is only invoked for potential matches, keeping the common case cheap.
