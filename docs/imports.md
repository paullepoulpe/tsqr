# Scope and imports

The same spelling can refer to different functions. The same function can have several spellings. A direct import constraint resolves both cases without a type checker.

```ts
import { log as write } from "logger";
import * as api from "logger";

write(message);             // matches
api.log(message);           // matches
function run(write: Function) {
  write(message);           // local parameter
}
```

## Bind the pattern name

::: code-group
```go [Go]
log := tsqr.Module("logger").Export("log")
calls := tsqr.Pattern("log($msg)").Import(log)
```
```rust [Rust]
let log = Module("logger").export("log");
let calls = Pattern::new("log($msg)")?.import(&[log])?;
```
:::

The pattern uses the export’s name. For a default export give it a local spelling with `Export("default").As("client")` or `export("default").alias("client")`. For a namespace use `"*"` and a local spelling. File paths such as `./src/log.ts` are relative to the working directory when you construct a module. Use package specifiers for dependencies.

The constraint checks imports in the current file. A re-export through another package or an assignment such as `const other = write` requires additional analysis.

## Inspect scope in a callback

| Question | Go | Rust |
|---|---|---|
| Where does this identifier come from? | `m.Binding(node)` | `m.binding(node)` |
| Would `window` be shadowed here? | `m.Lookup(node, "window")` | `m.lookup(node, "window")` |
| Is this a declared global? | `m.Global(node)` | `m.global(node)` |

A syntax scan can rule out a local parameter named `eval`. Establishing that a free name is declared by the project needs a checker. Keep that distinction when [interpreting evidence](./types.md).

## Request an output binding

A pattern import restricts the input. A template import asks the engine to make an export available in the output. At apply time tsqr resolves collisions, reuses existing aliases and accounts for remaining uses. [Migrate an API](./migrate.md) shows both sides together.
