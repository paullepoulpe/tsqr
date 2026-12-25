# Build a linter

Start with a report. Add an edit only when you can describe exactly which cases it handles.

## Check one expression

This rule asks for a review of a direct HTML assignment. It deliberately includes no automatic fix.

::: code-group
```go [Go]
writes := tsqr.Pattern("$el.innerHTML = $value")
engine.Rule("html").On(writes, func(m *tsqr.Match) {
    m.ReportAt(m.Node("value"), "Is this intended to be markup?")
})
```
```rust [Rust]
let writes = Pattern::new("$el.innerHTML = $value")?;
engine.rule("html").on(writes, |m| {
    m.report_at(m.node("value"), "Is this intended to be markup?");
});
```
:::

A field can have the same name in an unrelated application model. Add a [type constraint](./types.md) when you only want known DOM receivers. Use a callback to distinguish unknown receivers from definite mismatches.

## Cover additional spellings

A dot assignment leaves out bracket access and `+=`. Register [separate patterns](./patterns.md#spell-alternatives-explicitly) for those forms under the same diagnostic name. Check the exact assignment before attaching a rewrite. A safe edit for `=` might change the meaning of `+=`.

## Turn it into a command

The optional console runner handles path selection, project loading, parallel scanning, JSON and writing accepted edits. Register your rules on the supplied engine before returning it.

::: code-group
```go [Go]
// Import github.com/paullepoulpe/tsqr/console.
func main() {
    console.Run(func(typed bool) (*tsqr.Engine, error) {
        engine := new(tsqr.Engine)
        register(engine)
        return engine, nil
    })
}
```
```rust [Rust]
use tsqr::{Engine, Host, console::{self, Options, Rules}};
struct Checks;
impl Rules for Checks {
    fn engine<H: Host>(&self, _: &Options) -> Result<Engine<H>, String> {
        let mut engine = Engine::default();
        register(&mut engine)?;
        Ok(engine)
    }
}
fn main() {
    console::run(Checks, &[])
}
```
:::

Here `register` is your function containing the rule above. In Rust make it generic over `H: Host` so the command can choose Oxc or Tsrs. The [Go](https://github.com/paullepoulpe/safety-web/blob/main/cmd/safety-web/main.go) and [Rust](https://github.com/paullepoulpe/safety-web/blob/main/rust/src/main.rs) safety-web commands use this approach.
