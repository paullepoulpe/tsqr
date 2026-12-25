# Type evidence

A structural pattern can tell you that `value.send(1)` is a method call. A type check can tell you whether the receiver is assignable to a particular client.

::: code-group
```go [Go]
client := tsqr.Module("client-lib").Export("Client")
calls := tsqr.Pattern("$c.send($arg)").
    Where("c", tsqr.AssignableTo(client))
```
```rust [Rust]
let client = Module("client-lib").export("Client");
let calls = Pattern::new("$c.send($arg)")?
    .assignable_to("c", &[client]);
```
:::

Run this with a [project checker](./projects.md). Use `tsqr.Global("Element")` or `Export::global("Element")` for globals. Multiple targets in one assignability test form a union.

## Read the evidence

Suppose the target is `HTMLDivElement`. These are illustrative receiver types, subject to TypeScript’s structural assignability and narrowing at the call site.

| Evidence | Example | Assignable predicate |
|---|---|---|
| `Typed` | A known div | Pass |
| `Partial` | A div or an unrelated object | Fail |
| `Broad` | A supertype such as `Element` | Fail |
| `Unrelated` | A number | Fail |
| `Unknown` | `any`, no checker or missing target | Fail and record a skip |

For the actual classification in a handler, use `host.Relation(m.Checker, node, "HTMLDivElement")` in Go or `m.relation(node, &["HTMLDivElement"])` in Rust. This lets you report a possible match without offering a fix.

::: warning Negating a constraint
`Not(AssignableTo(...))` also passes on `Partial` and `Broad`. It asks whether assignability failed. If you need proof that the types are unrelated, check for `Unrelated` directly. A skip count of zero does not establish that every case was conclusive.
:::

## Separate evidence from reporting

A rule chooses how to use the evidence. A migration might require `Typed`. An audit might report `Partial` for human review. The finding’s confidence label defaults to `syntax` until the rule assigns another value. A typed scan alone does not set that field.
