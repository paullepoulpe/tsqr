# Replacement

## Core Interface

`Replacement` is the core abstraction for generating replacement code. It takes a `ReplacementContext` and produces a string of code.

```go
type Replacement interface {
    Text(ctx ReplacementContext) string
}
```

`ReplacementContext` provides per-file state needed during code generation:

```go
type ReplacementContext interface {
    EnsureImport(module string, export string) (localName string)
}
```

`EnsureImport` is idempotent: if the import already exists, it returns the existing local name; if not, it adds the import and returns the chosen local name.

Both `MatchContext` and `ReplacementContext` can be implemented by the same underlying struct, but the interfaces keep the concerns separate.

## Built-in Replacements

### Capture (dual role)

`Capture` implements both `Matcher` and `Replacement`. On the matching side it stores the matched node; on the replacement side it emits the node's original source text.

```go
type Capture struct {
    node *ast.Node
}

// Matcher interface
func (c *Capture) Match(ctx MatchContext, node *ast.Node) bool {
    c.node = node
    return true
}

func (c *Capture) Node() *ast.Node {
    return c.node
}

// Replacement interface
func (c *Capture) Text(ctx ReplacementContext) string {
    // Returns the original source text of the captured node
}
```

This makes `Capture` the bridge between matching and replacing — the same object is passed to both `Pattern` (as a `Matcher`) and `Template` (as a `Replacement`).

### Import (dual role)

`Import` also implements both `Matcher` and `Replacement` (see [import-matching.md](import-matching.md)).

As a `Replacement`, it emits the correct local name for the imported symbol, adding an import declaration if needed:

```go
func (imp *Import) Text(ctx ReplacementContext) string {
    // Calls ctx.EnsureImport() — returns existing local name or adds the import
}
```

When adding a new import, the local name defaults to the export name (e.g., export `"log"` → `import { log } from "..."`). If that name is already taken, the engine mangles — see below.

### EnsureImport collisions

`EnsureImport(module, export)` is idempotent per `(module, export)` pair: subsequent calls with the same pair return the same local name, whether the import already existed in the file or was added by a prior call in the same run.

When a new import is needed and the default local name (the export name) clashes with an existing binding, the engine picks an alternative:

```
name := export
if name ∈ UsedNames:
    name = modulePrefix(module) + PascalCase(export)
if name ∈ UsedNames:
    name = name + "_2", "_3", ... until free
```

- `modulePrefix` derives an identifier-safe camelCase prefix from the module path: strip `@scope/` if present, drop file extensions, take the last non-trivial segment (skip `index`), convert kebab/snake to camelCase. Examples: `old-logger` → `oldLogger`; `@company/old-logger/utils` → `utils`; `./utils/logger` → `logger`; `lodash-es` → `lodashEs`.
- For default and namespace imports there is no export name; the starting local name is just `modulePrefix(module)`. Further collisions append numeric suffixes.
- The engine returns the chosen local name from `EnsureImport`. Rules that compose via `Import` as a `Replacement` never see the name directly — `Template` splices it automatically.

#### UsedNames

`UsedNames` is a per-file set of identifiers the engine treats as already taken at module scope. It's built once during the initial parse (no extra walk) from:

- Import specifiers in existing `ImportDeclaration`s (same data the import map already needs).
- `VariableStatement` bindings (`const`/`let`/`var`), including destructuring and nested patterns.
- `FunctionDeclaration`, `ClassDeclaration`.
- `InterfaceDeclaration`, `TypeAliasDeclaration`, `EnumDeclaration`.
- Re-exported names from `export` declarations.

The set is **live**: each `EnsureImport` that allocates a new local name adds to it, so subsequent calls in the same run see the up-to-date state.

Inner-scope bindings (parameters, local `let`/`const` inside a function) are intentionally not tracked. Imports live at module scope; shadowing them from an inner scope doesn't affect whether the import itself compiles or resolves.

#### Hardcoded globals

`UsedNames` is seeded with a curated list of common global identifiers so `EnsureImport` never proposes a local name that would shadow one. The list is conservative — a fixed universe that covers ECMAScript, browser, Node, and worker environments without trying to be exhaustive of every DOM type:

- **ECMAScript constructors** — `Array`, `Object`, `Map`, `Set`, `WeakMap`, `WeakSet`, `Date`, `RegExp`, `Error`, `Promise`, `Proxy`, `Reflect`, `Symbol`, `BigInt`, `Number`, `String`, `Boolean`, `Function`.
- **Typed arrays** — `Int8Array`, `Uint8Array`, `Uint8ClampedArray`, `Int16Array`, `Uint16Array`, `Int32Array`, `Uint32Array`, `Float32Array`, `Float64Array`, `BigInt64Array`, `BigUint64Array`.
- **Error subtypes** — `TypeError`, `RangeError`, `SyntaxError`, `ReferenceError`, `URIError`, `EvalError`.
- **ECMAScript values** — `Math`, `JSON`, `console`, `globalThis`, `undefined`, `NaN`, `Infinity`.
- **ECMAScript functions** — `parseInt`, `parseFloat`, `isNaN`, `isFinite`, `encodeURI`, `encodeURIComponent`, `decodeURI`, `decodeURIComponent`.
- **Browser / DOM** — `window`, `document`, `navigator`, `location`, `history`, `screen`, `fetch`, `alert`, `confirm`, `prompt`, `setTimeout`, `setInterval`, `clearTimeout`, `clearInterval`, `requestAnimationFrame`, `cancelAnimationFrame`, `localStorage`, `sessionStorage`, `indexedDB`, `URL`, `URLSearchParams`, `Headers`, `Request`, `Response`, `Event`, `CustomEvent`, `EventTarget`, `FormData`, `Blob`, `File`, `FileReader`, `XMLHttpRequest`, `WebSocket`, `AbortController`, `AbortSignal`.
- **Node** — `process`, `Buffer`, `global`, `require`, `module`, `exports`, `__dirname`, `__filename`, `setImmediate`, `clearImmediate`.
- **Workers / shared** — `self`, `postMessage`, `importScripts`.

The list is hardcoded rather than environment-sniffed because a file's target environment isn't always knowable from inside the tool. Extending the list (or letting rules/runner extend it) is a future option if real collisions surface.

### Template

`Template` composes `Replacement`s using a TS/JS template string with placeholders. It mirrors `Pattern` on the matching side.

```go
tsqr.Template("newLogger.log(%e)", msg)
```

Placeholders (`%e`, `%s`) are bound to `Replacement`s positionally, same as `Pattern` binds to `Matcher`s. `%_` is not valid in templates (there's nothing to "wildcard" in output).

During code generation, each placeholder is replaced with the `.Text(ctx)` of its bound `Replacement`.

## Full Example

```go
func MigrateLogger(r *tsqr.Rule) {
    oldLoggerMod := &tsqr.Module{Path: "old-logger"}
    newLoggerMod := &tsqr.Module{Path: "new-logger"}

    oldLog := oldLoggerMod.Export("log")
    newLog := newLoggerMod.Export("log")
    msg := &tsqr.Capture{}

    r.On(tsqr.Pattern("%e(%e)", oldLog, msg), func(ctx *tsqr.RuleContext) {
        ctx.Report(ctx.Node(), "Use new-logger instead.")
        ctx.Replace(ctx.Node(), tsqr.Template("%e(%e)", newLog, msg))
    })
}
```

- `oldLog` serves as a `Matcher` in `Pattern` — matches any reference to `log` from `"old-logger"`
- `newLog` serves as a `Replacement` in `Template` — emits the correct local name for `log` from `"new-logger"`, auto-importing if needed
- `msg` serves dual duty — captures the argument during matching, emits its source text during replacement

## Replacement Diffing

When a rule replaces a node, the replacement often only changes a small part of the original text. For example, replacing `oldLogger.log(msg, opts)` with `newLogger.info(msg, opts)` — only `oldLogger` and `log` changed, the arguments are identical.

The engine automatically diffs the original source text of the replacement range against the generated replacement text (character-level, e.g., Myers diff) and decomposes the result into minimal `TextEdit`s covering only the parts that actually changed.

### Why

- **Fewer false conflicts**: Two rules can independently touch different parts of the same parent node without triggering a conflict error. For example, one rule changes the callee while another transforms an argument — these don't actually overlap.
- **More precise diffs**: When surfacing changes to the user, the diff shows exactly what changed rather than entire replaced spans.

### How it works

1. Rule callback calls `ctx.Replace(template)`.
2. Engine generates the full replacement text via `template.Text(ctx)`.
3. Engine reads the original source text for the matched node's span.
4. Engine diffs old vs new text, producing a list of minimal edits.
5. Each edit is recorded as a `TextEdit` with absolute source positions.

When the old and new text are identical (no actual change), no `TextEdit` is emitted. When the entire text is different, a single `TextEdit` covering the full span is produced — same as without diffing.

### Conflict detection

After diffing, conflicts are checked on the decomposed `TextEdit`s rather than the original replacement spans. Two edits conflict only if their character ranges actually overlap in the source text.

`InsertBefore`, `InsertAfter`, and `Replace` all lower to `TextEdit`s and use the same rule:
- `InsertBefore(node, x)` → zero-width edit at `node.Pos()`
- `InsertAfter(node, y)` → zero-width edit at `node.End()`
- `Replace(node, r)` → edit on `[node.Pos(), node.End())` (possibly decomposed)

Zero-width edits at the same offset do not overlap by this rule, so two inserts at the same point compose rather than conflict. Their order is not specified; if it ever matters in practice, tests will catch it and we'll pin down an ordering then.

## Output Modes

The runner provides two built-in output modes for replacement results:

- **Apply**: Write the modified file contents back to disk.
- **Diff**: Show a unified diff of the changes without modifying files (dry-run).
