# Scan a TypeScript project

Which `send(1)` calls belong to `Client` or a subclass? The [example project](https://github.com/paullepoulpe/tsqr/tree/main/testdata/types) includes lookalikes, an import alias, a union and an `any` receiver. Both examples use a tsconfig path as the first argument.

## Go

Run from the repository root.

```sh
go run ./examples/typed testdata/types/tsconfig.json
```

<<< @/../examples/typed/main.go

`host.Each` supplies the file and the corresponding checker. Pass that pair to `Scan`. A fresh parse of the same text would produce different nodes.

## Rust

Run from the repository root with Rust 1.101.

```sh
cargo run --manifest-path rust/Cargo.toml --example typed -- testdata/types/tsconfig.json
```

<<< @/../rust/examples/typed.rs

The Tsrs callback returns each file’s original source and either an outcome or a file error. In a batch tool collect the errors with their paths instead of panicking on the first one.

## Read the counts

<<< @/../examples/typed.txt

The four calls include a subclass and a non-null assertion. The `any` receiver accounts for the skip. The mixed union fails the constraint without a skip. [Why do those differ?](./types.md)

Use a project with dependencies installed. Both examples use one checker. With more checkers, callbacks can run concurrently. Keep per-file results separate and order them by file index before printing.
