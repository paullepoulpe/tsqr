# tsqr

Search and rewrite JavaScript and TypeScript by example. Write an expression, capture the parts that vary, and use imports or types to decide which matches to change.

[Documentation](https://paullepoulpe.github.io/tsqr/) · [Command line](docs/cli.md) · [Go and Rust rules](docs/rules.md)

## One function, many names

Suppose you want to switch Node tests from `deepEqual` to `deepStrictEqual`. Some files import the assertion under an alias. Others use the same name for a local function.

```diff
-import { deepEqual as same } from "node:assert";
+import { deepStrictEqual } from "node:assert";

-same(actual, expected, "IDs must agree");
+deepStrictEqual(actual, expected, "IDs must agree");

 function compare(same: (a: number, b: number) => boolean) {
   return same(1, 2);
 }
```

Here’s the whole migration. Run it without `-fix` first.

```sh
tsqr -from 'node:assert#deepEqual' -pattern 'deepEqual($$$args)' \
     -import 'node:assert#deepStrictEqual' -rewrite 'deepStrictEqual($$$args)' test
```

`-from` follows the imported function through its local name. The parameter in `compare` shadows that import, so its call stays put. `$$$args` carries all arguments through, including the optional failure message.

Add `-fix` **before** the path to write the edits. Run the tests afterward. Strict equality changes what the assertions accept.

## Get started

Build either implementation. Both provide the `tsqr` command and run the same [rewrite cases](testdata/rewrite).

**Go 1.27** · From a checkout

```sh
git clone https://github.com/paullepoulpe/tsqr.git
cd tsqr
go install ./cmd/tsqr
```

**Rust 1.101** · With Cargo

```sh
cargo install --locked --git https://github.com/paullepoulpe/tsqr.git tsqr
```

To try a read-only query in an existing project, start with a call you recognize.

```sh
tsqr -pattern 'console.log($$$args)' src
```

The output lists each location. Exit code **1** means there were matches, **0** means none, and **2** means an error. Quote patterns so the shell leaves the dollar signs intact.

## When the method name is too broad

A WebSocket and a custom client can both have a `send` method. Ask the TypeScript checker which one you have.

```sh
tsqr -project tsconfig.json -pattern '$socket.send($data)' -where 'socket=WebSocket'
```

The pattern captures the receiver as `socket`. The constraint requires it to be assignable to `WebSocket`. An unrelated client is ignored. A receiver typed as `any` is counted as skipped. The same query works with your own types, for example `-where 'socket=./src/transport.ts#Transport'`.

## When a query becomes a rule

Use the Go or Rust library when the decision depends on more than one expression. This Go rule recognizes a literal or a call to an imported sanitizer. The replacement receives the original expression, including the sanitizer call.

```go
clean := tsqr.Pattern("sanitize($input)").
    Import(tsqr.Module("safe").Export("sanitize"))

engine.Rule("render").Rewrite(
    tsqr.Pattern("render($value)").Where("value", tsqr.AnyOf(tsqr.StringLiteral(), clean)),
    tsqr.Template("show($value)"),
)
```

[Write your first rule](docs/rules.md) or see how [safety-web](https://paullepoulpe.github.io/safety-web/) uses tsqr to flag browser APIs and offer edits for review.

## Development

Go uses the TypeScript compiler. Rust uses Oxc for syntax scans and tsrs for typed scans. Both implementations share [fixtures](testdata) for matching, imports, type constraints and the exact text of edits.

```sh
go test ./...
(cd rust && cargo test --locked)
```
