# Replacement

## Core Interface

`Replacement` is the core abstraction for generating replacement code. It **reifies** a composable replacement description into a sequence of fragments — literal text authored by the rule, and AST-node references the engine reads from the source file.

```go
type Replacement interface {
    Reify(ctx ReplacementContext, w FragmentWriter)
}

type FragmentWriter interface {
    WriteText(s string)     // authored literal text
    WriteNode(n NodeSpan)   // engine emits source[n.Pos():n.End()]
}

type NodeSpan interface {
    Pos() int
    End() int
}
```

`NodeSpan` is an interface satisfied by `*ast.Node` directly (tsgo's AST nodes expose `Pos()` / `End()` methods) and by the `SkipTriviaNode` wrapper returned by `tsqr.SkipTrivia(n)`. See "Trivia and node spans" below.

`ReplacementContext` provides per-file state needed during reification:

```go
type ReplacementContext interface {
    EnsureImport(module *Module, export string) (localRef string)
}
```

`EnsureImport` is idempotent: if the import already exists, it returns the existing local reference; if not, it adds the import and returns the chosen reference. The engine consults the current file's detected module system to pick the right identifier off `*Module` (e.g., `module.ESM` or `module.Closure`) — callers never spell out a system-specific path. The returned string is not guaranteed to be a bare identifier; see [import-matching.md](import-matching.md) for the per-system resolution order.

Both `MatchContext` and `ReplacementContext` can be implemented by the same underlying struct, but the interfaces keep the concerns separate.

### Why fragments, not strings

Reifying to a fragment sequence rather than a flat string gives the engine two structural guarantees that a string-based interface can't:

- **Structural diffing.** Node fragments that are re-emitted at their original source position inside a `Replace` target stay anchored — their bytes never end up in a `TextEdit`, regardless of what a character diff algorithm might have chosen. See "Replacement Diffing" below.
- **Dead-import liveness.** The engine can enumerate the nodes actually re-emitted by a `Fix` and treat references inside them as live, without re-parsing the output text. See [import-matching.md](import-matching.md).

The same `Reify` call feeds both consumers; there is no separate introspection interface.

## Fix

A `Fix` is a composable value describing one or more edits to apply together. It is constructed from free-standing factories, mirroring how `Pattern` / `Template` are values rather than method calls:

```go
tsqr.Replace(n NodeSpan, r Replacement)      Fix   // replace n's source text with r's output
tsqr.InsertBefore(n NodeSpan, r Replacement) Fix   // insert r before n
tsqr.InsertAfter(n NodeSpan, r Replacement)  Fix   // insert r after n

// Composition
tsqr.Combine(fixes ...Fix) Fix
func (Fix) And(other Fix)  Fix   // fluent form
```

`*ast.Node` satisfies `NodeSpan` directly, so typical call sites pass nodes without wrapping. For the token-only span, pass `tsqr.SkipTrivia(node)`; see "Trivia and node spans" below. Any node in the file is a valid target — not just `ctx.Node()`.

Constructing a `Fix` does nothing by itself. The engine sees a `Fix` only when a rule submits it via one of:

- `ctx.Apply(fix)` — pure codemod path, no diagnostic.
- `ctx.Report(node, msg, fix)` — linter-style canonical fix, applied in `--fix` / apply mode. Pass `nil` as the `fix` argument for a diagnostic with no canonical fix.
- `ctx.Report(node, msg, fix, tsqr.Suggestion{Label: "...", Fix: s1}, ...)` — labeled alternatives, surfaced as LSP code actions but not auto-applied.

`Fix` is an interface type so `nil` is a legitimate "no fix" value. A single `Report` can carry a canonical `Fix` plus multiple `Suggestion` alternatives.

### Node references

`Replace` / `InsertBefore` / `InsertAfter` capture the given `NodeSpan` at construction time. The underlying `*ast.Node` (whether passed directly or wrapped in `SkipTriviaNode`) is only meaningful within the current callback — it refers to the current file's AST, which is released after the pass. Constructing a `Fix` in one callback and applying it in another callback (e.g., on a different file) is not supported.

### Trivia and node spans

tsgo follows TypeScript's convention and exposes two start positions:

- `node.Pos()` — position just after the previous token, so leading whitespace and comments are included.
- `getStart(node)` (tsgo's `scanner.GetTokenPosOfNode` or equivalent) — position of the node's first actual token, skipping leading trivia.

`node.End()` is the position just after the node's last token. Trailing trivia — comments and whitespace after that token — belongs to the *next* token in tsgo's model and is not part of the node's span in either form.

**Default: leading trivia is part of the node.** This matches how refactorings usually want to treat attached comments — deleting a JSDoc-attached declaration takes the JSDoc with it; replacing a declaration replaces its comment too.

| Operation | Span / position |
|---|---|
| `Replace(n, r)` | `[n.Pos(), n.End())` |
| `InsertBefore(n, r)` | at `n.Pos()` (before leading trivia) |
| `InsertAfter(n, r)` | at `n.End()` — trailing trivia belongs to the next token, so there's no symmetric question |
| `FragmentWriter.WriteNode(n)` from a `Capture` | `source[n.Pos():n.End()]` — splicing a captured node into a `Template` brings its attached leading comment along |

**Opt-out: `tsqr.SkipTrivia`.** For rules that want the node's token span only (wrapping transforms, textual splicing without dragging comments along), use the `SkipTrivia` wrapper:

```go
tsqr.Replace(tsqr.SkipTrivia(node), r)       // replaces [getStart(node), node.End())
tsqr.InsertBefore(tsqr.SkipTrivia(node), r)  // inserts at getStart(node)
msg.SkipTrivia()                              // sibling Replacement whose Reify emits [getStart(), End())
```

`tsqr.SkipTrivia(node *ast.Node) SkipTriviaNode` returns a small wrapper value whose `Pos()` skips leading trivia and whose `End()` equals `node.End()`. Both `*ast.Node` and `SkipTriviaNode` satisfy the `NodeSpan` interface, so Fix factories and `FragmentWriter.WriteNode` accept either uniformly. `*Capture` gets a symmetric `SkipTrivia() Replacement` method for the template side.

**Not handled by this knob.** Trailing-trivia cleanup (e.g., eating the `\n` after a removed statement so no blank line remains) is the formatter's job, not the Fix factory's. If real codemods surface a need for "full-line removal" semantics, we'll add `tsqr.FullLine(node)` as an additive API.

### Convenience helpers

Composition enables small helpers. Examples the library provides:

- `tsqr.Wrap(node, before, after)` — `Combine(InsertBefore(node, before), InsertAfter(node, after))`.
- `tsqr.Remove(node)` — `Replace(node, tsqr.Empty)` where `Empty` is a Replacement that emits `""`.

Rule authors can write their own.

## Built-in Replacements

### Capture (dual role)

`Capture` implements both `Matcher` and `Replacement`. On the matching side it stores the matched node; on the replacement side it reifies a single node fragment referring to that node.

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
func (c *Capture) Reify(ctx ReplacementContext, w FragmentWriter) {
    w.WriteNode(c.node)
}
```

This makes `Capture` the bridge between matching and replacing — the same object is passed to both `Pattern` (as a `Matcher`) and `Template` (as a `Replacement`).

`Capture` emits a node fragment spanning `[Pos(), End())` (including leading trivia); `capture.SkipTrivia()` returns a sibling `Replacement` whose `Reify` emits `[getStart(), End())` only. See "Trivia and node spans" above.

### Import (dual role)

`Import` also implements both `Matcher` and `Replacement` (see [import-matching.md](import-matching.md)).

As a `Replacement`, it emits the correct local name for the imported symbol, adding an import declaration if needed:

```go
func (imp *Import) Reify(ctx ReplacementContext, w FragmentWriter) {
    // EnsureImport routes to the active module system for the current file
    // and looks up the system-specific module identifier on imp.Module.
    localRef := ctx.EnsureImport(imp.Module, imp.Export)
    w.WriteText(localRef)
}
```

When adding a new import, the local name defaults to the export name (e.g., export `"log"` → `import { log } from "..."`). If that name is already taken, the engine mangles — see below.

### EnsureImport resolution and insertion (ESM files)

The rules below describe how `EnsureImport` behaves for files detected as ESM. Closure files use a parallel set of rules owned by `closureSystem` — summarized in [import-matching.md](import-matching.md); the per-file system dispatch is transparent to rule authors and to `ctx.EnsureImport` callers.

`EnsureImport(module, export)` covers named imports only in v1. Default and namespace imports are an additive extension — we'll ship them when a real rule needs to introduce one. The public surface for rule authors goes through `Module.Export(name)` → `Import` used as a `Replacement`; direct calls to `ctx.EnsureImport` from user code are rare.

The returned `localName` is **not guaranteed to be a bare identifier** — it's whatever expression refers to the export in the current file. For named imports it's an identifier; when the module is already imported as a namespace the return is a property-access expression (see case 2 below). Callers splice it into expression context, which `Template` already does.

#### Resolution order

Given `EnsureImport(module, export)`, the engine resolves in this order:

1. **Named import of `export` already exists** (possibly aliased) → return the existing local name. No mutation.

   ```ts
   import { log as l } from 'x';
   // EnsureImport('x', 'log') → "l"
   ```

2. **Namespace import of `module` exists** → return `<nsLocalName>.<export>` as a property-access expression. No mutation; no duplicate import added.

   ```ts
   import * as ns from 'x';
   // EnsureImport('x', 'log') → "ns.log"
   ```

3. **Named clause for `module` exists but doesn't include `export`** → merge into that clause. Append `, <newSpec>` before the closing `}`.

   ```ts
   import { foo } from 'x';
   // EnsureImport('x', 'bar') → modifies to `import { foo, bar } from 'x';`, returns "bar"
   ```

   If the module has multiple import lines, merge into the first one that has a named clause.

4. **Module imported only as default / side-effect / namespace (case 2 already handled)** → add a new named-import line. Do not mutate the existing line to combine (`import foo, { bar } from 'x'`-style) — simpler and still correct.

5. **Module not imported at all** → add a new named-import line at the append position (see below).

#### Append position

When the engine adds a new import declaration:

- If any top-level import declarations exist, append immediately after the last one.
- If no imports exist, insert after any leading directive prologue (`"use strict"`, `"use client"`, etc.) and leading comment/copyright block, before the first real statement.

No sorting, no grouping, no blank-line separation. Users with an opinionated import sorter (`eslint-plugin-import`, `@ianvs/prettier-plugin-sort-imports`) let that tool reorder after the rule pass.

#### Emission style

- Single quotes, semicolons, `{ x }` with spaces inside braces.
- `import { <export> } from '<module>';` for the simple case.
- `import { <export> as <localName> } from '<module>';` when collision mangling picks a non-default name.

The formatter of the user's choice can normalize quotes, semicolons, and multi-line brace formatting.

#### Non-goals (v1)

- Default / namespace import insertion (`EnsureDefaultImport`, `EnsureNamespaceImport`) — additive, deferred until needed.
- Alphabetical sorting, group-based ordering, blank-line-separated groups.
- Type-only imports (`import type { ... }`). New imports are always value imports; an existing `import type` clause is never merged into. If both forms end up present, that's accepted — the formatter or a type-import separation tool can normalize later.
- Mutating default-only / side-effect-only existing lines to combine with a new named clause.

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

Inner-scope bindings (parameters, local `let`/`const` inside a function) are not tracked in v1. This is a **known limitation**, not a non-issue: the hazard is not the import failing to compile, but a *splice site* sitting inside a scope that shadows the chosen name. Example: a migration emits `newLog(x)` inside `function f(newLog) { ... }` — the spliced reference silently binds to the parameter instead of the import. The future fix is mechanical with machinery the engine already has: at reify time, `ResolveName` the chosen local name at each splice position and mangle further if it resolves to anything other than the module-scope import. Until that lands, collision mangling guards module scope only, and rule authors migrating into codebases that shadow common names should review fix output.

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

Internally, `Template` pre-parses the template string once into an alternating sequence of literal chunks and placeholder indexes. Its `Reify` walks that sequence, forwarding literal chunks to `w.WriteText` and delegating each placeholder to the bound child's `Reify`. Nested `Template`s flatten naturally — the writer just accumulates the combined fragment stream.

#### Output whitespace

`Template` does best-effort cleanup of the output text so multi-line templates written as Go raw string literals stay readable and captured sub-expressions don't drag leading whitespace into the output:

- **Dedent the template string.** Strip leading and trailing blank lines; remove the common leading indentation (tabs or spaces, treated as distinct) from the remaining lines. No-op when the template has no newlines. Rule authors can therefore write:

  ```go
  tsqr.Template(`
      function wrap(x) {
          return %e;
      }
  `, expr)
  ```

  and get `function wrap(x) {\n    return <expr>;\n}` rather than the raw literal with its leading newline and outer indentation.

- **Trim each spliced placeholder value.** When `Template` delegates to a child for a placeholder, it wraps the outer `FragmentWriter` with a small trimming writer that buffers the child's emitted fragments, strips leading/trailing whitespace (spaces, tabs, newlines) from the combined output, and flushes the trimmed fragments onward. Internal whitespace is preserved. This prevents spurious spaces when a captured node's span includes leading whitespace trivia (e.g., a call argument on its own line whose `Pos()` starts right after the previous `(`).

The trim is scoped to `Template`'s per-placeholder delegation — a bare `Capture` reified directly (outside a `Template`) still emits its raw `[Pos(), End())` span.

There is **no continuation re-indentation**: a multi-line spliced value keeps its internal indentation. And **no guarantee of well-formatted output** — tsqr is a text transformer, not a pretty-printer. Users who want pretty output should run a formatter (prettier / dprint) on modified files after the rule pass.

## Full Example

```go
func MigrateLogger(r tsqr.Rule) {
    oldLoggerMod := &tsqr.Module{ESM: "old-logger", Closure: "my.old.logger"}
    newLoggerMod := &tsqr.Module{ESM: "new-logger", Closure: "my.new.logger"}

    oldLog := oldLoggerMod.Export("log")
    newLog := newLoggerMod.Export("log")
    msg := &tsqr.Capture{}

    r.On(tsqr.Pattern("%e(%e)", oldLog, msg), func(ctx *tsqr.RuleContext) {
        ctx.Report(
            ctx.Node(),
            "Use new-logger instead.",
            tsqr.Replace(ctx.Node(), tsqr.Template("%e(%e)", newLog, msg)),
        )
    })
}
```

- `oldLog` serves as a `Matcher` in `Pattern` — matches any reference to `log` from `"old-logger"`
- `newLog` serves as a `Replacement` in `Template` — emits the correct local name for `log` from `"new-logger"`, auto-importing if needed
- `msg` serves dual duty — captures the argument during matching, emits its source text during replacement

## Replacement Diffing

When a rule replaces a node, the replacement often only changes a small part of the original text. For example, replacing `oldLogger.log(msg, opts)` with `newLogger.info(msg, opts)` — only `oldLogger` and `log` changed, the arguments are identical.

The engine exploits the fragment structure returned by `Reify` to produce minimal `TextEdit`s, anchoring re-emitted node fragments to their original source bytes.

### Why

- **Fewer false conflicts**: Two rules can independently touch different parts of the same parent node without triggering a conflict error. For example, one rule changes the callee while another transforms an argument — these don't actually overlap.
- **Predictable minimality**: Node fragments re-emitted inside their own `Replace` target stay anchored by construction, not by the luck of a character diff.
- **More precise diffs**: When surfacing changes to the user, the diff shows exactly what changed rather than entire replaced spans.

### How it works

1. Rule callback submits a `Fix` via `ctx.Apply(fix)` or as the `fix` argument of `ctx.Report`.
2. For each `Replace(target, r)` inside the `Fix`, the engine drives `r.Reify(ctx, w)` with an engine-supplied `FragmentWriter` that records the ordered fragment sequence.
3. The engine walks the fragments in order, maintaining a cursor starting at `target.Pos()`:
   - A **node fragment** whose source span `[p, e)` lies inside the target and satisfies `p >= cursor` is an **anchor**: the engine flushes any pending literal text as a single `TextEdit(cursor..p, pending)` and advances the cursor to `e`. The bytes `[p, e)` are left untouched — no edit is emitted across them.
   - A **literal text fragment**, or a node fragment that falls outside the target / violates the cursor ordering, is accumulated as pending literal text rendered by reading the referenced bytes.
4. At the end, any remaining pending literal text becomes `TextEdit(cursor..target.End(), pending)`.
5. `InsertBefore(target, r)` lowers to a zero-width edit at `target.Pos()`; `InsertAfter(target, r)` lowers to a zero-width edit at `target.End()`. The inserted text is obtained by rendering `r`'s fragments into a plain string (no anchoring — there's no target span to anchor against).

When the old and new text for a region are identical (no actual change), no `TextEdit` is emitted. When the entire target is different, a single `TextEdit` covering the full span is produced — same outcome as without fragment anchoring.

### Conflict detection

Conflicts are checked on the emitted `TextEdit`s, not the original replacement spans. Two edits conflict only if their character ranges actually overlap in the source text.

`InsertBefore`, `InsertAfter`, and `Replace` all lower to `TextEdit`s and use the same rule:
- `InsertBefore(n, x)` → zero-width edit at `n.Pos()`
- `InsertAfter(n, y)` → zero-width edit at `n.End()`
- `Replace(n, r)` → edit(s) covering a subset of `[n.Pos(), n.End())`, split around anchored node fragments

Zero-width edits at the same offset do not overlap by this rule, so two inserts at the same point compose rather than conflict. They compose in **submission order** — the order their `Fix`es were submitted during the file's single pass (walk order, then handler registration order within a node). Pinning the order matters: it is what makes the per-file determinism guarantee in [internals.md](internals.md) hold unconditionally, rather than depending on map iteration order.

## Output Modes

The runner provides two built-in output modes for replacement results:

- **Apply**: Write the modified file contents back to disk.
- **Diff**: Show a unified diff of the changes without modifying files (dry-run).
