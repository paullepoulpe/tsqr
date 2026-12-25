# Go API

Import `github.com/paullepoulpe/tsqr`. See [setup](./go.md) for the required compiler adapter. Use `go doc -all github.com/paullepoulpe/tsqr` in a consuming module for the signatures of your installed revision.

## Registration

| Call | Contract |
|---|---|
| `new(tsqr.Engine)` | Create an empty engine. Finish registration before concurrent scans. |
| `e.Rule(name)` | Get a registration handle. Every attached handler uses that diagnostic name. |
| `r.On(p, func(m *tsqr.Match) { … })` | Run code for each structural match. |
| `r.Rewrite(p, t)` | Register a template. Incompatible or undeclared captures panic at setup. |
| `e.Scan(file, checker)` | Return a `Result` with `Findings` and `Skipped`. Pass nil for syntax only. |

`tsqr.Parse(path, source)` uses the extension to choose the dialect. For typed input use [host.Open and host.Each](./projects.md#go). The checker belongs to its own file tree.

## Pattern and predicate

`Pattern(text)` produces a compiled pattern. Keep the return value of each builder. A builder derives a new value.

| Call | Purpose |
|---|---|
| `p.Import(exports...)` | Require [direct imports](./imports.md). Use `Module(path).Export(name).As(local)` for an alias. |
| `p.IncludingTypeArguments()` | Accept explicit type arguments on the outer call or constructor. |
| `p.Where(name, matcher)` | Check every node of a declared capture. |
| `p.Test(m, node)` | Try a nested pattern with private captures. |
| `p.Match(m)` | Rematch the current root and replace captures on success. |
| `Predicate(fn)` | Adapt `func(*Match, *ast.Node) bool`. |
| `StringLiteral()`, `AssignableTo(exports...)` | Check literals or [type evidence](./types.md). |
| `AllOf`, `AnyOf`, `Not` | [Compose predicates](./matchers.md) in source order. |

## Match

`Match` embeds a `Site`. Inspect `Root`, `Receiver`, `Key`, `Args` and `Value` when present. `Simple` identifies a plain assignment and `Computed` identifies bracket access. Use `m.Checker` only when available.

| Call | Result |
|---|---|
| `m.Node(name)`, `m.Nodes(name)` | A compiler node or node slice. Undeclared names panic. |
| `m.Span(node)`, `m.Text(node)` | UTF-8 byte range and original text. |
| `m.Binding(node)`, `m.Lookup(node, name)`, `m.Global(node)` | [Name resolution](./imports.md). |
| `m.Report(help)`, `m.ReportAt(node, help)` | A pointer to a finding. Set its fields immediately. |
| `m.Skip()` | Increment the skipped counter. Return from the handler yourself. |
| `m.Replace(t)` | Report with a fix or a withheld reason. Returns the finding. |
| `m.Render(t)` | Return a patch and error without reporting. |

## Edits

`Template(text)` supports `Bind(name, text)`, `Import(exports...)` and `Retire(modules...)`. `Rename` yields a patch for a matched key. `ReplaceNode`, `InsertBefore` and `InsertAfter` return individual edits.

`Fixes(findings, includeSuggestions)` selects edits. `Apply(path, original, patch)` returns the edited string and an error. [Read about composition](./edits.md) before combining changes from multiple rules.

Source by topic · [Engine](https://github.com/paullepoulpe/tsqr/blob/main/engine.go) · [Patterns](https://github.com/paullepoulpe/tsqr/blob/main/pattern.go) · [Patches](https://github.com/paullepoulpe/tsqr/blob/main/edits.go)
