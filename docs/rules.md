# Rules and findings

An engine holds named rules. A rule groups one or more patterns under a diagnostic name. Each matching registration gets its own callback against the original file.

## Choose the action

| When | Go | Rust |
|---|---|---|
| Every match gets the same replacement | `Rewrite(pattern, template)` | `rewrite(pattern, template)?` |
| You need to inspect, report, suggest or skip | `On(pattern, handler)` | `on(pattern, handler)` |

Within a callback, `Node` / `node` retrieves one capture. `Nodes` / `nodes` retrieves the whole list. `Text` / `text` reads the original source. The match belongs to the callback. Save findings or source ranges for later use.

## Choose the diagnostic location

Highlight the argument readers need to review, even when a future fix will replace the whole call.

::: code-group
```go [Go]
engine.Rule("review-render").On(tsqr.Pattern("render($value)"), func(m *tsqr.Match) {
    m.ReportAt(m.Node("value"), "Check the intended output.")
})
```
```rust [Rust]
engine.rule("review-render").on(Pattern::new("render($value)")?, |m| {
    m.report_at(m.node("value"), "Check the intended output.");
});
```
:::

Use `Report` / `report` for the whole expression. Use `Skip` / `skip` when essential type information is missing. Return without reporting for an ordinary near miss.

## Offer a choice

When changing behavior is a judgment call, attach a suggestion to a finding. In a handler for `$el.innerHTML = $value`, after checking the receiver, you could offer a property rename.

::: code-group
```go [Go]
edits := m.Rename("textContent")
f := m.Report("Should the markup be shown literally?")
f.Suggestions = append(f.Suggestions, tsqr.Suggestion{
    Title: "Display as text", Edits: edits,
})
```
```rust [Rust]
let edits = m.rename("textContent");
let finding = m.report("Should the markup be shown literally?");
finding.suggestions.push(tsqr::Suggestion {
    title: "Display as text".into(), edits, preferred: false,
});
```
:::

`Fixes(findings, false)` selects automatic fixes only. Passing `true` selects the automatic fix first, otherwise the sole suggestion or the unique preferred alternative. Multiple alternatives without a unique preference produce no edit. See [patch application](./edits.md).

## Refine a match

Use `p.Match(m)` or `p.matches(m)` on the current root to test a more specific shape. A success replaces the active captures. A failure leaves them intact. A [nested predicate](./matchers.md) instead keeps its captures private. Choose the predicate when the outer template still needs its original captures.
