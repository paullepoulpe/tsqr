# Matchers

A capture answers “which node?” A matcher answers “does that node meet my condition?” Put the test on a pattern to drop other matches. Run the test inside a callback when the other matches deserve a different action.

## Combine tests

Allow a string literal or the result of `sanitize`, except when that call wraps a literal. This example matches the name by spelling. [Bind the import](./imports.md) when its origin matters.

::: code-group
```go [Go]
dynamic := tsqr.Pattern("sanitize($source)").
    Where("source", tsqr.Not(tsqr.StringLiteral()))
calls := tsqr.Pattern("render($value)").
    Where("value", tsqr.AnyOf(tsqr.StringLiteral(), dynamic))
```

```rust [Rust]
let dynamic = Pattern::new("sanitize($source)")?
    .filter("source", not(string_literal()));
let calls = Pattern::new("render($value)")?
    .filter("value", any_of([string_literal(), dynamic.predicate()]));
```
:::

| Input | Result |
|---|---|
| `render("Hello")` | First branch succeeds. |
| `render(sanitize(input))` | Second branch succeeds. `value` is `sanitize(input)`. |
| `render(sanitize("Hello"))` | Inner test fails. |
| `render(input)` | Neither branch succeeds. |

The inner pattern owns `source`. The outer template can use `$value`. Referring to `$source` in a registered outer rewrite fails at registration.

## Evaluation order

- `AllOf` / `all_of` stops at the first failure. Repeated conditions on a pattern also require all tests to pass.
- `AnyOf` / `any_of` stops at the first success. A successful alternative clears skips from earlier alternatives in that group.
- `Not` / `not` inverts a boolean result. A missing type check remains skipped. [Partial evidence](./types.md) behaves differently.
- A list condition tests every element. An empty list passes. Use a required first argument to demand a nonempty list.

## Supply a predicate

Here the check requires the exact source spelling `null`. Parentheses or a cast change the text.

::: code-group
```go [Go]
// ast comes from github.com/microsoft/TypeScript/tsc/shim/ast.
isNull := tsqr.Predicate(func(m *tsqr.Match, n *ast.Node) bool {
    return m.Text(n) == "null"
})
```

```rust [Rust]
let is_null = tsqr::Predicate::<tsqr::oxc_host::Oxc>::new(
    |m, node| m.text(node) == "null"
);
```
:::

Keep predicates free of edits and reports. A later condition can still fail. For a manual check inside a callback use `matcher.Test(m, node)` or `matcher.test(m, node)`.
