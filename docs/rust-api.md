# Rust API

The crate is a [Git dependency](./rust.md). For exact signatures and trait bounds run `cargo doc --no-deps --open` inside the repository’s `rust/` directory.

## Engine and host

`Engine::<Oxc>::default()` creates a syntax engine. Use `Engine::<Tsrs>::default()` for a project. A function taking `&mut Engine<H>` with `H: Host` can register shared rules.

| Call | Contract |
|---|---|
| `engine.rule(name)` | Borrow a registration handle for one diagnostic name. |
| `rule.on(pattern, handler)` | Register a `Send + Sync + 'static` callback. Capture compiled values with `move`. |
| `rule.rewrite(pattern, template)?` | Check template references and register the fix. |
| `oxc_host::scan(&engine, path, source)?` | Return an `Outcome` with `findings` and `skipped`. |
| `tsrs_host::open`, `source_files`, `scan` | Build a program and [scan its files](./projects.md#rust) with checker callbacks. |

## Patterns

`Pattern::new(text)?` and `Template::new(text)?` parse expressions. Invalid input returns an error. `filter` and capture accessors panic on undeclared names.

| Call | Purpose |
|---|---|
| `p.import(&[export])?` | Require a direct import. Use `Module(path).export(name).alias(local)` for an alias. |
| `p.including_type_arguments()` | Accept explicit type arguments at the call or constructor root. |
| `p.filter(name, predicate)` | Apply a predicate to every captured node. |
| `p.assignable_to(name, &[export])` | Require positive evidence. `Export::global(name)` targets globals. |
| `p.predicate()` | Consume the pattern to make a nested predicate with private captures. |
| `p.matches(m)` | Rematch the current root and replace captures on success. |
| `Predicate::new(f)` | Wrap a custom node test. Combine with `all_of`, `any_of` or `not`. |

## Match and outcome

The callback borrows `Match`. `m.site` contains the expression’s root, receiver, key, arguments and flags. For a write, `args[0]` is the assigned value. `H::view(node)` gives a common view of host syntax.

| Call | Result |
|---|---|
| `m.node(name)`, `m.nodes(name)` | One native node or a slice. Use the slice for lists. |
| `m.span(node)`, `m.text(node)` | UTF-8 byte range and source text. |
| `m.binding(node)`, `m.lookup(node, name)`, `m.global(node)` | Name resolution. |
| `m.relation(node, names)`, `m.stringy(node)` | [Evidence](./types.md) about globals or string values. |
| `m.report(help)`, `m.report_at(node, help)` | Borrow a mutable finding. Help takes `&'static str`. |
| `m.skip()` | Increment the skipped counter. |
| `m.replace(&template)` | Report a fix or withheld reason. Returns unit. |
| `m.render(&template)?` | Build a patch without reporting. |

## Patches

Use `template.bind(name, text)`, `.import(&[export])?` or `.retire(&[module])` to derive a template. `m.rename` returns a patch. `replace_node`, `insert_before` and `insert_after` return individual edits.

Select changes with `fixes(&outcome.findings, include_suggestions)` and pass the patch to `apply(path, source, patch)?`. [Patch examples](./edits.md) cover nested edits and conflicts.

Source by topic · [Engine](https://github.com/paullepoulpe/tsqr/blob/main/rust/src/lib.rs) · [Patterns](https://github.com/paullepoulpe/tsqr/blob/main/rust/src/pattern.rs) · [Patches](https://github.com/paullepoulpe/tsqr/blob/main/rust/src/edits.rs)
