# Import Matching

## Problem

In real linting/refactoring, you need to match a specific *imported symbol* — not just any variable with a particular name. The same symbol can appear under different local names depending on how it was imported:

```ts
import { log } from "old-logger";           // direct
import { log as oldLog } from "old-logger"; // aliased
import oldLogger from "old-logger";          // default import
import * as logger from "old-logger";        // namespace → logger.log()
```

## API

### Module

A `Module` represents an importable package. Individual exports are derived from it:

```go
oldLogger := &tsqr.Module{Path: "old-logger"}

log  := oldLogger.Export("log")
warn := oldLogger.Export("warn")
def  := oldLogger.Default()
```

Each `.Export()` / `.Default()` returns an `*Import`, which is a `Matcher`.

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

Before running matchers on a file, the engine scans the file's top-level import declarations and builds an import map. Each entry stores the actual AST node from the import declaration, not just the string name:

```go
type ImportEntry struct {
    ModulePath string
    ExportName string
    LocalName  string
    LocalNode  *ast.Node  // the identifier node in the import declaration
}
```

```
local name "log"    → {module: "old-logger", export: "log",       kind: named,     localNode: <node>}
local name "oldLog" → {module: "old-logger", export: "log",       kind: named,     localNode: <node>}  // aliased
local name "logger" → {module: "old-logger", export: namespace,   kind: namespace, localNode: <node>}  // namespace
```

Storing the declaration node enables scope-aware reference tracking (see below).

### Namespace imports

Namespace imports (`import * as foo from '...'`) are modeled as a single entry with `kind: namespace`. They differ from named imports in two ways:

- **Matching**: References appear as property accesses (`foo.bar`) rather than bare identifiers. `Import.Match` checks if the left-hand side of a property access resolves to the namespace identifier and the right-hand side matches the export name.

- **Reference tracking**: References to the namespace identifier `foo` are tracked as a whole — any use of `foo` counts (property access, passed as argument, assigned to variable, etc.). The import is dead only if `foo` has zero surviving references. This is conservative: we don't try to track which individual exports are used through the namespace, just whether the namespace binding is still referenced anywhere.

### Import.Match(ctx, node)

The `MatchContext` (see [matcher.md](matcher.md)) provides the import map. `Import.Match` uses it to resolve nodes:

- **Identifier node**: look up the identifier's name in `ctx.Imports`. Match if it resolves to the right module + export.
- **Property access node** (`a.b`): check if `a` is a namespace import from the right module in `ctx.Imports`, and `b` matches the export name.

This handles all import styles automatically — the user writes one `Import` matcher and it matches regardless of how the symbol was imported.

## Usage with Pattern

`Import` is a `Matcher`, so it can be used as a placeholder binding inside `Pattern`:

```go
oldLogger := &tsqr.Module{Path: "old-logger"}
log := oldLogger.Export("log")
msg := &tsqr.Capture{}

r.On(tsqr.Pattern("%e(%e)", log, msg), func(ctx *tsqr.RuleContext) {
    ctx.Report(ctx.Node(), "Use newLogger.log instead.")
})
```

This matches any of:
- `log(msg)` (direct import)
- `oldLog(msg)` (aliased import)
- `logger.log(msg)` (namespace import)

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

After the walk, the engine determines which import specifiers are dead:

1. For each imported symbol, check if **every** reference node falls within a replacement span.
2. Also check if the symbol was re-ensured via `EnsureImport` (in which case it's still alive regardless).
3. If all references are covered by replacements and the symbol was not re-ensured → the specifier is dead.

Dead specifiers are removed from the import declaration. If all specifiers in a declaration are dead, the entire declaration is removed — **unless** the import has no specifiers (side-effect import like `import "polyfill"`), which is always preserved.

For namespace imports, the specifier is the entire `* as foo` binding. It is removed only if the namespace identifier has zero surviving references of any kind — not just property accesses matched by rules, but any use of the identifier (passed as value, assigned, etc.).

## Implementation Notes

- Import resolution is **lightweight**: scan import declarations, build a local binding map.
- Scope resolution uses tsgo's binder, which is lighter than the full type checker — it does name resolution without type inference.
- The fast name check (step 1) ensures scope analysis is only invoked for potential matches, keeping the common case cheap.
