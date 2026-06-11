# Pattern DSL

## Overview

`Pattern` is an implementation of the `Matcher` interface (see [matcher.md](matcher.md)) that performs structural matching using TS/JS code snippets with placeholders.

```go
// Pattern returns a TopLevelMatcher
msg := &tsqr.Capture{}
tsqr.Pattern("oldLogger.log(%e)", msg)
```

## Placeholders

| Placeholder | Syntactic position | Matcher required | Description |
|---|---|---|---|
| `%e` | Expression | Yes | Matches an expression. Must have a corresponding positional `Matcher`. |
| `%s` | Statement | Yes | Matches a statement. Must have a corresponding positional `Matcher`. |
| `%_` | Expression | No | Wildcard. Matches any expression. Skipped in positional matcher assignment. |

Placeholders exist for **expression and statement positions only**. There are no placeholders for types, parameters, class members, or property names in v1 — patterns that need to inspect those match the smallest enclosing expression/statement and examine children in the callback (or use a custom `Matcher`).

### Positional matcher assignment

Every `%e` and `%s` placeholder **must** have a corresponding `Matcher` passed to `tsqr.Pattern()`. Matchers are assigned to placeholders **positionally** (left-to-right, skipping `%_`).

```go
a, b := &tsqr.Capture{}, &tsqr.Capture{}

// %e(1) -> a, %_(skipped), %e(2) -> b
tsqr.Pattern("foo(%e, %_, %e)", a, b)
```

Passing the same `Matcher` value at two positions is allowed but does **not** express equality between the matched nodes; for `Capture` it is last-write-wins (see [matcher.md](matcher.md) — "Binding contract").

Since each placeholder position takes a `Matcher`, you can use any matcher — not just `Capture`:

```go
// Only match when the argument is a string literal
tsqr.Pattern("console.log(%e)", tsqr.MatcherFunc(func(ctx tsqr.MatchContext, node *ast.Node) bool {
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
    MatchVariadic(ctx MatchContext, nodes []*ast.Node) bool
}
```

`CaptureVariadic` implements both `Matcher` (for single-node use) and `VariadicMatcher` (for consuming remaining siblings). When `Pattern` detects `VariadicMatcher` at the last position, it calls `MatchVariadic` with all remaining sibling nodes instead of `Match` with a single node.

Only the **last** `%e`/`%s` position can be variadic. A `VariadicMatcher` at any other position is an error.

A trailing variadic position matches **zero or more** remaining siblings — `Pattern("foo(%e)", rest)` with a `CaptureVariadic` also matches `foo()`, binding an empty slice. To require at least one node, put a plain capture before the variadic (`Pattern("foo(%e, %e)", first, rest)`).

## Structural Matching

When `Pattern.Match(node)` is called, the pattern AST and the candidate subtree are compared recursively. The contract, per pattern/candidate node pair:

1. **Placeholder pattern nodes** delegate to the bound positional `Matcher` (`%_` matches any expression unconditionally).
2. **Kind equality.** The pattern node's `Kind` must equal the candidate's, else no match.
3. **Token-bearing / scalar data.** All semantically significant non-child data for the kind must be equal: identifier text, literal text (string / numeric / template), operator tokens (binary / prefix / postfix), assignment operators, optional-chaining markers (`?.`), modifier flags, keyword identity.
4. **Children.** Recurse pairwise over the kind's child slots. Node lists match element-wise with equal lengths (except a trailing `VariadicMatcher` — see above). A `nil` child matches only a `nil` child.

A match succeeds only if the entire structure matches and all positional matchers return true. Trivia — comments and whitespace — never participates in matching.

**Patterns match exactly what they spell.** A pattern written with `.` does not match `?.`; `=` does not match `+=`. There are no implicit equivalences — what you read in the pattern string is what fires. Covering equivalent forms of a sink is done by registering one pattern per form, typically via an expansion helper that writes the variants out mechanically (see [safety-web.md](safety-web.md) — "Pattern-expansion helpers").

**Coverage status (v1).** The implementation specializes the common expression/statement kinds and falls back to generic positional child comparison for the long tail of tsgo's 400+ kinds. The generic fallback can over-match for kinds whose significant data is not stored as children (e.g., flags or tokens); kinds found to matter are promoted to explicit handling. The contract above is the spec; the fallback's gaps are tracked as an implementation gap, not a semantics change.

## Templates

Templates use the same placeholder syntax but for **generating** code. Each placeholder position is bound positionally to a `Replacement` — typically the same `Capture` used on the matching side:

```go
tsqr.Template("newLogger.log(%e)", msg)
```

Templates are parsed the same way as patterns. During rewriting, each placeholder delegates to its bound `Replacement`'s fragment output (see [replacement.md](replacement.md) for the fragment model and output whitespace handling).
