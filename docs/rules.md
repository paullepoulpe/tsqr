# Writing a tsqr rule

[Quick start](../README.md) · [Command line](cli.md) · [Pattern reference](#pattern-reference)

Use a rule when a migration needs more than one pattern or the decision to edit depends on a capture. Register a `Rewrite` for a fixed replacement or an `On` handler to inspect each match.

The examples below implement the logger migration from the quick start. You can run them against a string in memory.

## Register a migration in Go

Save this as `main.go` in a new directory under the tsqr checkout and run `go run .` there. To use a separate module, add both local replacements from [safety-web’s go.mod](https://github.com/paullepoulpe/safety-web/blob/main/go.mod), adjusting the paths to your tsqr checkout. Go only reads replacements from the main module.

```go
package main

import (
    "fmt"
    "github.com/paullepoulpe/tsqr"
)

func main() {
    const file = "/logger.ts"
    const src = `import { log as write } from "old-logger";
write(format(user));`
    e := new(tsqr.Engine)
    r := e.Rule("migrate-logger")
    oldLog := tsqr.Module("old-logger").Export("log")
    newInfo := tsqr.Module("new-logger").Export("info")
    r.Rewrite(
        tsqr.Pattern("log($msg)").Import(oldLog),
        tsqr.Template("info($msg)").Import(newInfo),
    )

    result := e.Scan(tsqr.Parse(file, src), nil)
    updated, err := tsqr.Apply(file, src, tsqr.Fixes(result.Findings, false))
    if err != nil {
        panic(err)
    }
    fmt.Println(updated)
}
```

Set the name once with `e.Rule(name)`. Every handler you register through that rule inherits the name. Go checks pattern and template syntax when you construct them. Invalid syntax or a missing capture in a registered rewrite panics during setup. The command line reports registration errors before scanning files.

Try replacing the input with the following snippet. Only the first call refers to the imported logger.

```ts
import { log as write } from "old-logger";
write(format(user));
function local(write: (s: string) => void) {
  write("leave me alone");
}
```

The first call becomes `info(format(user))` if `info` is free. The engine picks an alias if needed. It checks for remaining uses before removing the old binding and preserves module side effects by default.

## Register the same rule in Rust

Save this as `rust/examples/logger.rs` and run `cargo run --example logger` from `rust/`. Use `Oxc` for syntax and local imports. For a typed run, use `tsqr::tsrs_host::Tsrs` as the engine host.

```rust
use tsqr::{Engine, Module, Pattern, Template, apply, fixes, oxc_host::{self, Oxc}};

fn main() -> Result<(), String> {
    let file = "/logger.ts";
    let src = r#"import { log as write } from "old-logger";
write(format(user));"#;
    let mut engine = Engine::<Oxc>::default();
    let old_log = Module("old-logger").export("log");
    let new_info = Module("new-logger").export("info");
    engine.rule("migrate-logger").rewrite(
        Pattern::new("log($msg)")?.import(&[old_log])?,
        Template::new("info($msg)")?.import(&[new_info])?,
    )?;

    let result = oxc_host::scan(&engine, file, src)?;
    let updated = apply(file, src, fixes(&result.findings, false))?;
    println!("{updated}");
    Ok(())
}
```

Both examples print the same result.

```ts
import "old-logger";
import { info } from "new-logger";
info(format(user));
```

## Combine conditions on a capture

Match `render("hello")` or `render(sanitize("hello"))`. The inner pattern checks the argument to `sanitize`. Its capture names are private, so the outer `$value` still refers to the entire `sanitize("hello")` call.

```go
inner := tsqr.Pattern("sanitize($value)").Where("value", tsqr.StringLiteral())
p := tsqr.Pattern("render($value)").Where("value",
    tsqr.AnyOf(tsqr.StringLiteral(), inner))
```

```rust
use tsqr::{Pattern, any_of, oxc_host::Oxc, string_literal};

let inner = Pattern::new("sanitize($value)")?.filter("value", string_literal());
let p = Pattern::<Oxc>::new("render($value)")?
    .filter("value", any_of([string_literal(), inner.predicate()]));
```

`AllOf` stops at the first failure. `AnyOf` stops at the first success. `Not` reverses a definite result and leaves a missing type check skipped. Rust spells these `all_of`, `any_of` and `not`. Both engines evaluate conditions from left to right and check every element of a list capture.

Wrap a custom function with `tsqr.Predicate(fn)` in Go or `Predicate::new(f)` in Rust. Keep reporting and edits in the handler.

## Inspect a match before editing

Use a callback when some matches need review. Here the receiver must be assignable to an exported type, so the scan needs a TypeScript project. The callback leaves calls with a literal `null` argument for manual review.

```go
replacement := tsqr.Template("$client.newMethod($arg)")
e.Rule("client-migration").On(tsqr.Pattern("$client.oldMethod($arg)").
    Where("client", tsqr.AssignableTo(tsqr.Module("client-lib").Export("Client"))),
    func(m *tsqr.Match) {
        if m.Text(m.Node("arg")) == "null" {
            m.Report("Check how the new method handles null.").Confidence = "typed"
            return
        }
        m.Replace(replacement)
    })
```

A match is valid only during its callback. Keep the engine and compiled patterns between scans. Read captures and submit edits inside the callback.

## Build a patch

A patch groups edits against one original file. Use `m.Render(template)` for expressions with captures. For literal text, you can also target individual nodes. In a Go callback, the following patch wraps a single argument and anchors the diagnostic on that argument.

```go
arg := m.Node("arg")
patch := tsqr.Patch{m.InsertBefore(arg, "wrap("), m.InsertAfter(arg, ")")}
m.ReportAt(arg, "Wrap this argument.").Fix = patch
```

Use `tsqr.Apply(file, src, patch)` or `tsqr::apply(file, src, patch)` without a diagnostic when you already have the edits. To apply the automatic fixes from a scan, pass `tsqr.Fixes(result.Findings, false)` or `tsqr::fixes(&result.findings, false)`. Passing `true` includes accepted suggestions.

Literal edits use the original source spans. The caller supplies spacing and parentheses. Templates preserve captured source and may add extra parentheses. Structural rewrites can change formatting or be withheld if the renderer sees a possible comment in discarded text.

## Pattern reference

| Task | Example |
|---|---|
| Capture one argument | `fn($arg)` |
| Ignore one argument | `fn($_)` |
| Capture remaining arguments, including zero | `fn($first, $$$rest)` |
| Match the literal identifier `$state` | `$$state($value)` |
| Require either of two types in Go | `tsqr.AssignableTo(tsqr.Global("Element"), tsqr.Global("ShadowRoot"))` |
| Supply a computed property name in Go | `tsqr.Template("$obj.$name()").Bind("name", getter)` |

Use a different capture name for each input position. A bare capture cannot be a pattern root. For a variadic splice use the same list syntax in the replacement. See the [shared cases](../testdata/rewrite/cases.json) for examples.

## Before applying a migration

Test a match, a near miss and an ambiguous case. Include aliases, comments, nested expressions and a name collision. Inspect the diff in a clean checkout and run the migration again to catch repeated edits. Parsing alone cannot catch a changed evaluation order or a dropped side effect.
