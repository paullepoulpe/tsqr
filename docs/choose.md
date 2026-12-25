# Go or Rust?

Choose the language of the program that will own your rules. Then decide whether each scan needs a type checker. Both implementations can run either kind of scan.

## Choose a library

| | [Go](./go.md) | [Rust](./rust.md) |
|---|---|---|
| Good fit | Go tools that work directly with the TypeScript compiler | Rust analyzers that use Oxc or need a typed tsrs pass |
| Callback | A `*tsqr.Match` with compiler AST nodes | A `Match` parameterized by the host and its node type |
| Setup | A Go module and a versioned compiler adapter replacement | A Git dependency and Cargo lockfile |
| Invalid rule | Constructors and registration can panic | Constructors and rewrite registration return `Result`. Invalid capture lookups can panic. |

Rules are native code. A Go callback cannot run in Rust. Share TypeScript test inputs and expected results when implementing the same policy twice.

## Choose a scan

**Syntax** is enough to match a call, follow a direct import or reject a shadowed name. Go parses with the TypeScript compiler. Rust uses Oxc.

**Types** matter when `send` should match a specific client or you need evidence about a union. Go uses the same compiler with a checker. Rust uses the Tsrs host, which parses and checks its own tree. [Run a typed scan](./projects.md) against your project settings.

An existing Rust rule can be generic over `H: Host` when it uses shared operations. Code that inspects a specific parser’s nodes needs that host.

## If you only need a binary

Choose the toolchain you already have. The [safety-web measurements](https://paullepoulpe.github.io/safety-web/bench.html) found lower elapsed time and memory use for Rust on the measured projects, with some differences in syntax errors. These are workload-specific results.
