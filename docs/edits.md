# Templates and patches

A template describes the expression you want. A patch describes edits against a particular version of the source. Rendering and applying are separate so a tool can collect findings and let a reader choose which changes to make.

## Keep the captured expression

```diff
-2 * unwrap(unwrap(a + b))
+2 * (a + b)
```

The rule `unwrap($x)` → `$x` keeps the inner expression exactly once. The inner rewrite travels with it. Parentheses preserve the grouping. A simple rename can preserve surrounding comments and spacing. Rebuilding a more complex expression can change formatting.

## Compute a property name

In a callback for `$obj.$method()`, a lookup table could map `getName` to `name`. Compile the template once. Bind only a validated identifier.

::: code-group
```go [Go]
property := tsqr.Template("$obj.$prop")
engine.Rule("getter").On(tsqr.Pattern("$obj.$method()"), func(m *tsqr.Match) {
    if m.Text(m.Node("method")) == "getName" {
        m.Replace(property.Bind("prop", "name"))
    }
})
```
```rust [Rust]
let property = Template::new("$obj.$prop")?;
engine.rule("getter").on(Pattern::new("$obj.$method()")?, move |m| {
    if m.text(m.node("method")) == "getName" {
        m.replace(&property.bind("prop", "name"));
    }
});
```
:::

## Build an edit directly

Use `Replace` / `replace` to report and attach a template fix together. Use `Render` / `render` when you want to handle failure or offer that patch as a suggestion.

For literal text, these examples wrap one argument in a callback for `use($arg)`.

::: code-group
```go [Go]
arg := m.Node("arg")
patch := tsqr.Patch{m.InsertBefore(arg, "wrap("), m.InsertAfter(arg, ")")}
m.ReportAt(arg, "Wrap this argument.").Fix = patch
```
```rust [Rust]
let arg = m.node("arg");
let patch = vec![m.insert_before(arg, "wrap("), m.insert_after(arg, ")")];
m.report_at(arg, "Wrap this argument.").fix = patch;
```
:::

Literal inserts and `ReplaceNode` / `replace_node` use exact source spans. You own spacing, punctuation and grouping.

## When a change cannot be applied

- **Withheld at rendering.** Replacing `square(next())` with `next() * next()` would call a function twice. Discarding comments or moving an optional chain can also withhold an edit. Inspect the finding’s reason.
- **Conflict at application.** Two edits may need incompatible versions of the same range. Applying the patch returns an error. Keep the original source.
- **Semantically wrong but valid.** Swapping arguments can change evaluation order. Run the program’s tests even after a successful rewrite.

Apply all selected edits to the exact source you scanned, once per file. Offsets are UTF-8 bytes with an exclusive end. Import resolution happens during application. A serialized edit’s text is a preview and cannot reproduce every combined patch.
