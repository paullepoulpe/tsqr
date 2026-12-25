# Migrate an imported API

Suppose tests use Node’s `deepEqual` through several local names. Switch the imported assertion to `deepStrictEqual` and keep the original arguments. Strict comparison can change which tests pass.

## Describe the migration

::: code-group
```go [Go]
assert := tsqr.Module("node:assert")
engine.Rule("strict-assert").Rewrite(
    tsqr.Pattern("deepEqual($$$args)").Import(assert.Export("deepEqual")),
    tsqr.Template("deepStrictEqual($$$args)").Import(assert.Export("deepStrictEqual")),
)
```
```rust [Rust]
engine.rule("strict-assert").rewrite(
    Pattern::new("deepEqual($$$args)")?
        .import(&[Module("node:assert").export("deepEqual")])?,
    Template::new("deepStrictEqual($$$args)")?
        .import(&[Module("node:assert").export("deepStrictEqual")])?,
)?;
```
:::

`$$$args` preserves the optional message as well as the values under test. An explicit `$left, $right` pattern would skip three-argument calls.

## Check the boundary

```diff
-import { deepEqual as same } from "node:assert";
+import { deepStrictEqual } from "node:assert";

-same(actual, expected, "IDs must agree");
+deepStrictEqual(actual, expected, "IDs must agree");

 function compare(same: (a: number, b: number) => boolean) {
   return same(1, 2);
 }
```

The parameter shadows the import. The call inside `compare` keeps its local meaning.

## Moving between packages

If the last binding disappears from `old-lib`, tsqr normally keeps `import "old-lib";` for side effects. Remove that import only when retiring the package is intentional.

::: code-group
```go [Go]
next := tsqr.Template("info($msg)").
    Import(tsqr.Module("new-lib").Export("info")).
    Retire("old-lib")
```
```rust [Rust]
let next = Template::new("info($msg)")?
    .import(&[Module("new-lib").export("info")])?
    .retire(&["old-lib"]);
```
:::

Check a file that already binds `info` and one that still uses another export. Rerun the rule on its own output. See [import fixtures](https://github.com/paullepoulpe/tsqr/blob/main/testdata/rewrite/imports.json) for expected file text.
