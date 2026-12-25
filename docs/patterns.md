# Patterns and captures

A pattern is a TypeScript expression with holes. Each hole binds a node in the parsed source. Whitespace, comments and commas inside a nested call do not change the number of arguments.

## Read a match

```ts
// Pattern
$client.send($first, $$$rest)

// Source
queue.send(encode(a, b), retry, timeout)
```

| Capture | Value | Access |
|---|---|---|
| `client` | `queue` | `Node("client")` or `node("client")` |
| `first` | `encode(a, b)` | `Node("first")` or `node("first")` |
| `rest` | `retry` and `timeout` | `Nodes("rest")` or `nodes("rest")` |

`queue.send(payload)` matches with an empty list. `queue.send()` fails because `first` is required. A list can have zero elements. Asking for a single node on an empty list can panic.

## Syntax reference

| Syntax | Meaning |
|---|---|
| `$x` | Capture one expression. A spread argument needs a list capture. |
| `$_` | Match one node without binding it. |
| `$$$args` | Capture the remaining arguments at the end of a call or constructor. |
| `$$$_` | Discard the remaining arguments. |
| `$$state(x)` | Match the literal identifier `$state`. |
| `$obj.$key` | Capture the property name of a dot access. |
| `$obj[$key]` | Capture the expression between brackets. |

Use distinct capture names in the input. `f($x, $x)` is invalid. For an equality check, bind two names and compare them in a callback. Comparing source text and checking whether two identifiers resolve to the same binding answer different questions.

## Supported roots

Start with a call, construction, property access, write or binary expression. Examples include `load($x)`, `new Client($url)`, `$o.name`, `$o.name = $v` and `$a ?? $b`. A bare `$x`, a sequence of statements and a wildcard in the middle of an argument list are invalid. A capture can hold syntax that cannot itself be a pattern root.

## Spell alternatives explicitly

`$el.innerHTML = $html` selects a simple dot assignment. To include bracket access or concatenation, register those forms on the same rule.

::: code-group
```go [Go]
rule := engine.Rule("markup")
for _, source := range []string{
    "$el.innerHTML = $html",
    `$el["innerHTML"] = $html`,
    "$el.innerHTML += $html",
} {
    rule.On(tsqr.Pattern(source), func(m *tsqr.Match) {
        m.ReportAt(m.Node("html"), "Review HTML insertion.")
    })
}
```

```rust [Rust]
let mut rule = engine.rule("markup");
for source in [
    "$el.innerHTML = $html",
    r#"$el["innerHTML"] = $html"#,
    "$el.innerHTML += $html",
] {
    rule.on(Pattern::new(source)?, |m| {
        m.report_at(m.node("html"), "Review HTML insertion.");
    });
}
```
:::

Registering several patterns works like alternatives when the shapes are disjoint. Overlapping registrations can both report. For several conditions on one capture, use [matcher combinators](./matchers.md).

## Optional and generic calls

`obj?.send(x)` and `obj.send?.(x)` put the optional check in different places. Spell each form in the pattern. By default `read($x)` excludes `read<T>(v)`. Opt in when the outer call’s type arguments do not affect your decision.

::: code-group
```go [Go]
read := tsqr.Pattern("read($x)").IncludingTypeArguments()
```

```rust [Rust]
let read = Pattern::new("read($x)")?.including_type_arguments();
```
:::

This also works on constructors. It leaves nested calls strict and does not capture or replay type arguments. A template that rebuilds the call can drop them. Prefer a diagnostic or a narrow name edit when they must survive. Writing a specific type argument directly in the pattern is unsupported.
