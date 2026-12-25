<script setup>
import Capture from './.vitepress/theme/Capture.vue'
</script>

# Write rules in Go or Rust

tsqr lets you describe JavaScript and TypeScript expressions in their own syntax, then inspect the matched nodes in your program.

::: code-group
```go [Go]
engine := new(tsqr.Engine)
engine.Rule("rename").Rewrite(
    tsqr.Pattern("$client.send($body)"),
    tsqr.Template("$client.publish($body)"),
)
```

```rust [Rust]
let mut engine = tsqr::Engine::<tsqr::oxc_host::Oxc>::default();
engine.rule("rename").rewrite(
    tsqr::Pattern::new("$client.send($body)")?,
    tsqr::Template::new("$client.publish($body)")?,
)?;
```
:::

<Capture />

<div class="choices">

[Start with Go →](./go.md) [Start with Rust →](./rust.md) [Help me choose](./choose.md)

</div>

## What happens when you scan?

1. **Register** a rule once. A pattern describes the expression and names the nodes you want to keep.
2. **Match** against a file. The engine checks syntax, then any constraints you added. The rule above would also rename a WebSocket call. [Require a receiver type](./types.md) to narrow it.
3. **Decide** what each match means. Use `Rewrite` for a fixed change or [a callback](./rules.md) to report a problem and offer alternatives.
4. **Apply** selected [patches](./edits.md) to the original text. You get a new string. Your program decides whether to save it.

## Where to go next

[Migrate an imported API](./migrate.md) to handle aliases and shadowing, [build a linter](./linter.md) to explain an issue without editing, or [test a rule](./testing.md) on a near miss. For a one-off search, use the [command line](./cli.md).
