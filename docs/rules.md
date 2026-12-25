# Write a rule

Imagine migrating `render(value)` to `show(value)`. You want to start with two cases you understand and leave everything else for review.

```diff
 import { sanitize as clean } from "safe";
-render("Hello");
-render(clean(input));
+show("Hello");
+show(clean(input));
 render(input);
```

The two edits have the same shape. The decision depends on the argument. Capture it as `$value`, then accept either a literal or a call to the imported sanitizer. The word `clean` alone tells you nothing about which function was called.

## Go

Start a new module. The second command tells Go where to find the adapter for TypeScript’s internal compiler packages. Go reads replacements from the consuming module, so keep this line alongside the tsqr dependency.

```sh
go mod init example.com/render
go mod edit -replace=github.com/microsoft/TypeScript/tsc/shim/ast=github.com/paullepoulpe/tsqr/shim/ast@v0.0.0-20261225101310-e2e5b0e417c0
go get github.com/paullepoulpe/tsqr@e2e5b0e417c0
```

Save this as `main.go` and run `go run .`.

```go
package main

import (
    "fmt"

    "github.com/paullepoulpe/tsqr"
)

func main() {
    engine := new(tsqr.Engine)
    clean := tsqr.Pattern("sanitize($input)").
        Import(tsqr.Module("safe").Export("sanitize"))
    calls := tsqr.Pattern("render($value)").
        Where("value", tsqr.AnyOf(tsqr.StringLiteral(), clean))

    engine.Rule("render").Rewrite(calls, tsqr.Template("show($value)"))

    const file = "/page.ts"
    const src = `import { sanitize as clean } from "safe";
render("Hello");
render(clean(input));
render(input);`
    result := engine.Scan(tsqr.Parse(file, src), nil)
    updated, err := tsqr.Apply(file, src, tsqr.Fixes(result.Findings, false))
    if err != nil {
        panic(err)
    }
    fmt.Println(updated)
}
```

Go validates patterns and templates at registration. A malformed expression or an unknown capture in a registered rewrite panics during setup. Build the engine once and reuse it for each file.

## Rust

Start a binary crate with `cargo new render`. In its `Cargo.toml` add the following line under `[dependencies]`.

```toml
tsqr = { git = "https://github.com/paullepoulpe/tsqr.git", rev = "e2e5b0e417c0" }
```

Replace `src/main.rs` and run `cargo run` from the crate. Oxc handles syntax and local imports. Use the `Tsrs` host for project types.

```rust
use tsqr::{Engine, Module, Pattern, Template, any_of, apply, fixes, string_literal};
use tsqr::oxc_host::{self, Oxc};

fn main() -> Result<(), String> {
    let mut engine = Engine::<Oxc>::default();
    let clean = Pattern::new("sanitize($input)")?
        .import(&[Module("safe").export("sanitize")])?;
    let calls = Pattern::new("render($value)")?
        .filter("value", any_of([string_literal(), clean.predicate()]));

    engine.rule("render").rewrite(calls, Template::new("show($value)")?)?;

    let file = "/page.ts";
    let src = r#"import { sanitize as clean } from "safe";
render("Hello");
render(clean(input));
render(input);"#;
    let result = oxc_host::scan(&engine, file, src)?;
    let updated = apply(file, src, fixes(&result.findings, false))?;
    println!("{updated}");
    Ok(())
}
```

## How the match works

1. `render($value)` selects calls with one argument.
2. `AnyOf` tries the literal check first. A string or a template without substitutions passes immediately.
3. For a call, the inner pattern checks the import. A local function also named `clean` fails.
4. The template gets the complete outer `$value`. For the second call that is `clean(input)`. Using the inner `$input` instead would silently remove the sanitizer.

Nested captures are private. A condition on a list capture applies to every item. Keep predicates free of edits and diagnostics.

| Go | Rust | Stops when |
| --- | --- | --- |
| `AllOf` | `all_of` | A condition fails |
| `AnyOf` | `any_of` | A condition succeeds |
| `Not` | `not` | Its child returns a result. Missing type evidence stays skipped. |

For a custom test, wrap a function with `tsqr.Predicate` or `Predicate::new`. For a type constraint, use `tsqr.AssignableTo(tsqr.Global("Element"))` or `assignable_to(&[Export::global("Element")])` with a typed host.

## Report a decision instead of editing

Replace the `Rewrite` registration with an `On` callback to ask for review. Anchor the finding on the expression the reader needs to inspect.

```go
engine.Rule("review-render").On(tsqr.Pattern("render($value)"), func(m *tsqr.Match) {
    value := m.Node("value")
    m.ReportAt(value, "Should this value be displayed as text or interpreted as HTML?")
})
```

`ReportAt` records a finding. Read `result.Findings` to display it. Calling `Apply` alone will leave the source unchanged because the report carries no edit.

Use `m.Replace(template)` for a template fix or `m.Render(template)` to build a patch before deciding what to report. A match and its nodes belong to the current callback. Patches refer to offsets in the original file.

## Test the boundary

Try a local parameter named `clean`, a template containing an interpolation, and a call with two arguments. All three should stay unchanged. Run the rule on its own output as well. The second pass should produce no further edits.

For larger examples, compare the [Go tests](../matcher_test.go) and [Rust tests](../rust/tests/matchers.rs) against their [shared fixture](../testdata/matchers).
