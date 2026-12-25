# Your first Rust rule

Migrate `render(value)` to `show(value)` for literals and a known imported sanitizer. Leave other calls intact and report the argument that needs review.

## Try it from a checkout

With Rust 1.101 run `cargo run --example render` inside the repository’s `rust/` directory. To start your own tool, run `cargo new render` and add this line under `[dependencies]` in `render/Cargo.toml`.

```toml
tsqr = { git = "https://github.com/paullepoulpe/tsqr.git", rev = "42864b9a7670" }
```

## Read the rule

The Oxc host resolves direct imports without opening a project. `on` receives every one-argument call. The callback uses `known.test` to choose between an edit and a review finding. A `filter` would discard the cases we want to report.

Save this as `src/main.rs` in your new crate and run `cargo run`.

<<< @/../rust/examples/render.rs

## Inspect the result

<<< @/../examples/render.txt

`clean.predicate()` checks a nested pattern with private captures. The outer `$value` remains the whole `clean(input)` call. The last line stays in place because `report_at` carries no edit by default.

The callback owns its compiled predicates and template through `move`. Keep per-file results outside the borrowed match. For types, [use Tsrs](./projects.md#rust). See the [Rust API](./rust-api.md) for host-specific details.
