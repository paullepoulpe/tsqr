# tsqr

A Go and Rust library for writing linters and codemods for TypeScript and JavaScript. Describe a piece of code with a TypeScript expression. Use the captured nodes to report a problem, suggest an edit or rewrite the file.

[How it works](https://paullepoulpe.github.io/tsqr/) · [First rule in Go](https://paullepoulpe.github.io/tsqr/go.html) · [First rule in Rust](https://paullepoulpe.github.io/tsqr/rust.html)

## Rename an imported function

```go
engine := new(tsqr.Engine)
engine.Rule("strict-assert").Rewrite(
    tsqr.Pattern("deepEqual($$$args)").
        Import(tsqr.Module("node:assert").Export("deepEqual")),
    tsqr.Template("deepStrictEqual($$$args)").
        Import(tsqr.Module("node:assert").Export("deepStrictEqual")),
)
```

The rule follows the import through an alias. A local parameter with the same spelling stays untouched.

```diff
-import { deepEqual as same } from "node:assert";
+import { deepStrictEqual } from "node:assert";

-same(actual, expected, "IDs must agree");
+deepStrictEqual(actual, expected, "IDs must agree");

 function compare(same: (a: number, b: number) => boolean) {
   return same(1, 2);
 }
```

See the [Rust equivalent and migration guide](https://paullepoulpe.github.io/tsqr/migrate.html). Strict equality can change test results. Review the diff and run your tests.

## Build a tool

- [Choose Go or Rust](https://paullepoulpe.github.io/tsqr/choose.html) based on the tool you are extending. Both support syntax, imports and project types.
- [Write a callback](https://paullepoulpe.github.io/tsqr/rules.html) to decide which matches to edit and which need review.
- [Scan a TypeScript project](https://paullepoulpe.github.io/tsqr/projects.html) when a method name alone is too broad.
- [Try a pattern from the shell](https://paullepoulpe.github.io/tsqr/cli.html) without writing a program.

[safety-web](https://github.com/paullepoulpe/safety-web) uses tsqr to review browser API calls.

## Development

Run `go test ./...` and `(cd rust && cargo test --locked)`. Both implementations use the same [fixtures](testdata). Preview the [handbook](docs) with `cd docs && npm ci && npm run dev`.
