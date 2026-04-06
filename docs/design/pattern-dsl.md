# Pattern DSL

## Overview

`Pattern` is an implementation of the `Matcher` interface (see [matcher.md](matcher.md)) that performs structural matching using TS/JS code snippets with placeholders.

```go
// Pattern returns a Matcher
tsqr.Pattern("oldLogger.log(%e)", tsqr.Capture(&msg))
```

## Placeholders

| Placeholder | Syntactic position | Matcher required | Description |
|---|---|---|---|
| `%e` | Expression | Yes | Matches an expression. Must have a corresponding positional `Matcher`. |
| `%s` | Statement | Yes | Matches a statement. Must have a corresponding positional `Matcher`. |
| `%_` | Expression | No | Wildcard. Matches any expression. Skipped in positional matcher assignment. |

### Positional matcher assignment

Every `%e` and `%s` placeholder **must** have a corresponding `Matcher` passed to `tsqr.Pattern()`. Matchers are assigned to placeholders **positionally** (left-to-right, skipping `%_`).

```go
a, b := &tsqr.Capture{}, &tsqr.Capture{}

// %e(1) -> a, %_(skipped), %e(2) -> b
tsqr.Pattern("foo(%e, %_, %e)", a, b)
```

Since each placeholder position takes a `Matcher`, you can use any matcher — not just `Capture`:

```go
// Only match when the argument is a string literal
tsqr.Pattern("console.log(%e)", tsqr.MatcherFunc(func(node *ast.Node) bool {
    return node.Kind == ast.KindStringLiteral
}))

```

## Parsing Strategy

Patterns are not valid TS/JS (they contain `%e`, `%s`, `%_`). To parse them:

1. **Preprocess**: Scan the pattern string and replace placeholders with syntactically valid stubs:
   - `%e` and `%_` -> dummy identifier (e.g., `__tsqr_0`, `__tsqr_1`)
   - `%s` -> dummy statement (e.g., `__tsqr_0;`)
2. **Parse**: Feed the preprocessed string to tsgo's parser (`parser.ParseSourceFile`)
3. **Map back**: Walk the resulting AST and identify nodes that correspond to placeholder stubs (by matching the generated names). Record which placeholder index each stub node represents.

The result is a **pattern AST** — a normal tsgo AST where certain nodes are tagged as placeholders with their index and type.

## Variadic Matching

When the last `%e` placeholder in a pattern is bound to a `CaptureVariadic`, the pattern matches that position and all remaining siblings. No special placeholder syntax is needed — the behavior comes from the matcher type.

```go
first := &tsqr.Capture{}
rest := &tsqr.CaptureVariadic{}

// Matches foo(x, y, z, ...) — first captures x, rest captures [y, z, ...]
tsqr.Pattern("foo(%e, %e)", first, rest)
```

Internally, `Pattern` checks if the last positional matcher implements the `VariadicMatcher` interface:

```go
type VariadicMatcher interface {
    MatchVariadic(ctx *MatchContext, nodes []*ast.Node) bool
}
```

`CaptureVariadic` implements both `Matcher` (for single-node use) and `VariadicMatcher` (for consuming remaining siblings). When `Pattern` detects `VariadicMatcher` at the last position, it calls `MatchVariadic` with all remaining sibling nodes instead of `Match` with a single node.

Only the **last** `%e`/`%s` position can be variadic. A `VariadicMatcher` at any other position is an error.

## Structural Matching

When `Pattern.Match(node)` is called:

1. Compare `node` against the root of the pattern AST structurally (same `Kind`, same shape)
2. For non-placeholder pattern nodes: compare literally (identifier names, operator tokens, etc.)
3. For placeholder nodes: delegate to the positional `Matcher` for that placeholder
4. A match succeeds only if the entire structure matches and all positional matchers return true

## Templates

Templates use the same placeholder syntax but for **generating** code. They appear in `tsqr.Template()` calls with `tsqr.Node(var)` to splice captured nodes:

```go
tsqr.Template("newLogger.log(%e)", tsqr.Node(msg))
```

Templates are parsed the same way as patterns. During rewriting, placeholder positions are replaced with the source text of the spliced nodes.
