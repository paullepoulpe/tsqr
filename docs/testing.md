# Test a rule

Test the locations a reader sees and the exact source a developer would commit. A count alone cannot tell you whether the rule acted on the right call.

## Pick cases that disagree

For the [first rule](./go.md), keep the direct import `import { sanitize as clean } from "safe"` in scope.

| Input | Expected action |
|---|---|
| `render("plain")` | Rewrite to `show("plain")` |
| `render(clean(input))` | Rewrite to `show(clean(input))` |
| `render(input)` | Report on `input` and leave the source intact |
| `render(clean(input))` inside a function with its own `clean` parameter | Report for review |
| `render(a, b)` | Ignore the different arity |

Add cases for comments, a conflicting import name, a nested match and a missing type. Check the original rule name and diagnostic span along with the output.

## Run the examples

From a checkout, run the same program in both languages and compare stdout with the [expected result](https://github.com/paullepoulpe/tsqr/blob/main/examples/render.txt).

```sh
go run ./examples/render
(cd rust && cargo run --locked --example render)
```

The [matcher fixtures](https://github.com/paullepoulpe/tsqr/tree/main/testdata/matchers) exercise a stricter variant where the sanitizer’s argument must also be literal. The [rewrite cases](https://github.com/paullepoulpe/tsqr/tree/main/testdata/rewrite) cover import accounting, conflicts and withheld edits.

## Run twice

Scan the edited string again with a fresh parse. For a completed migration, applying the second set of automatic edits should leave the text unchanged. Outstanding review findings may remain. Run the project’s checker and tests to catch changes in runtime behavior.
