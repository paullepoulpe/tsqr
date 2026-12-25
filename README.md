# tsqr

Find and rewrite JavaScript and TypeScript using patterns that look like the code you want to change.

```diff
-import { log as write } from "old-logger";
-write(format(user));
+import "old-logger";
+import { info } from "new-logger";
+info(format(user));
```

The pattern for this migration is `log($msg)`. tsqr follows the import alias, captures the entire `format(user)` expression, and leaves unrelated functions named `write` alone. It keeps the old module’s side effects unless you explicitly retire it.

[Command line](docs/cli.md) · [Write rules in Go or Rust](docs/rules.md) · [Shared test cases](testdata/rewrite)

## Try it

Build either implementation from the repository root. Both accept the same commands. You only need one toolchain.

**Go 1.27**

```sh
go build -o bin/tsqr ./cmd/tsqr
```

**Rust 1.101** with rustup

```sh
(cd rust && cargo build --release --locked)
mkdir -p bin
cp rust/target/release/tsqr bin/tsqr
```

Create a small module in a temporary directory. The package names are examples. This scan needs no installed JavaScript dependencies.

```sh
demo=$(mktemp -d)
cat > "$demo/logger.ts" <<'TS'
import { log as write } from "old-logger";
write(format(user));
function local(write: (s: string) => void) {
  write("leave me alone");
}
TS
```

Find calls to the imported logger. Single quotes keep the shell from expanding `$msg`.

```sh
bin/tsqr -pattern 'log($msg)' -from 'old-logger#log' "$demo/logger.ts"
```

Expect one match on line 2. **Exit code 1 means findings**, including when a fix succeeds. Exit code 0 means no findings and 2 means an error.

Add a replacement and write the change with `-fix`. Omit `-fix` to see which matches have a rewrite available.

```sh
bin/tsqr -pattern 'log($msg)' -from 'old-logger#log' \
  -rewrite 'info($msg)' -import 'new-logger#info' -fix "$demo/logger.ts"
cat "$demo/logger.ts"
```

You should see the change at the top of this page. The local function stays untouched. Run the search again to confirm there are no remaining calls.

## Choose what to match

| If you want to find… | Use |
| --- | --- |
| A call with exactly one argument | `log($msg)` |
| A method with any number of arguments | `$client.send($$$args)` |
| A write to a property | `$el.innerHTML = $html` |
| An expression where the left operand is unimportant | `$_ ?? $fallback` |
| A call to the literal identifier `$state` | `$$state($value)` |

Patterns match expressions. Comments and strings containing the same text do not count. For a type constraint, give tsqr a project and name the capture without its dollar sign.

```sh
bin/tsqr -project testdata/types/tsconfig.json \
  -pattern '$client.send(1)' -where 'client=client-lib#Client'
```

The [included project](testdata/types) produces four matches and one skipped check. tsqr skips a candidate when it cannot establish the required type. For your own project, install its dependencies first.

## Before rewriting a project

Start with a clean working tree. Scan without `-fix`, narrow the pattern, then apply the rewrite and inspect the diff. Run the project’s type checker and tests. A syntactically valid transformation can still change evaluation order or remove a side effect.

For multiple patterns, custom predicates or diagnostics, use the [rule author guide](docs/rules.md). [safety-web](https://github.com/paullepoulpe/safety-web) is a separate application built on tsqr.

## Development

The [Go package](engine.go) uses the TypeScript compiler through a [small adapter](shim/ast). The [Rust crate](rust) uses Oxc for syntax and tsrs for typed scans. Both run against the same [fixtures](testdata).

```sh
go test ./...
(cd rust && cargo test --locked)
```
