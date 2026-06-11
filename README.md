# tsqr — TypeScript Query & Replace

tsqr is a Go library for writing **type-aware** linters and codemods for
TypeScript / JavaScript, built directly on Microsoft's
[tsgo](https://github.com/microsoft/typescript-go) compiler. Rules are plain Go
functions that match AST structure with a small pattern DSL and may consult the
**real type checker** — so a rule can ask "is this receiver actually a DOM
`Element`?", not just "is this property named `innerHTML`?".

This repo also contains **safety-web**, a downstream rule set that detects
unsafe web APIs (XSS sinks), shipped as a CLI and an LSP server, plus a research
tool that runs those rules across popular npm packages.

> Design docs live in [`docs/design/`](docs/design/). This README describes
> what is **implemented and tested** in this repository.

## Why type-aware

The same property name means very different things depending on the receiver:

```ts
el.innerHTML = userInput;        // DOM Element  → real XSS sink
stream.write(chunk);             // Node stream  → harmless
process.stdout.write(line);      // any-typed    → unknown
```

A purely syntactic linter flags all three (`.write`/`.innerHTML` by name). tsqr
resolves the receiver's type through tsgo's checker and reports:

- **high confidence** (error) when the receiver is confirmed to be the banned
  type (or a subtype);
- **low confidence** (warning) when it matched by pattern but types couldn't
  confirm it (untyped file, `any`-typed receiver, or DOM libs unavailable);
- **nothing** when the receiver is a concrete type that is definitely not the
  sink (e.g. a Node parser's `write`).

This makes high-confidence findings trustworthy and keeps the noisy long tail
visibly separate.

## Repository layout

```
tsqr/                 core rule-authoring API: Matcher, Pattern, Capture,
                      Import, Template, Rule, RuleContext, Diagnostic
tsqr/runner/          orchestration: builds a typed program, walks files,
                      collects diagnostics/edits
tsqr/internal/        engine internals: pattern parser, import map, AST walk,
                      typed-program builder (internal/program)
shim/                 generated re-exports of tsgo internals (ast, parser,
                      checker, compiler, tsoptions, bundled, vfs, scanner ...)
                      via type aliases + //go:linkname
rules/                separate module (depends on tsqr)
  safety_web/         the safety-web rule set + per-rule snapshot fixtures
  internal/sw/        shared matchers/helpers (CouldBe, GlobalRef, ...)
  cmd/safety-web/     CLI + LSP server
  cmd/npmscan/        npm corpus scanner
editors/
  vscode-safety-web/  thin VS Code extension that launches the LSP server
```

The shim packages let tsqr use tsgo's `internal/*` types directly. Each is its
own module under the `github.com/microsoft/typescript-go/shim/...` path (so
Go's `internal` rule permits the import) and is wired in via `replace`
directives — see [`docs/design/tsgo-integration.md`](docs/design/tsgo-integration.md).

## safety-web CLI

```sh
cd rules && go build -o safety-web ./cmd/safety-web

# lint (type-aware by default)
./safety-web check path/to/src ...

# emit JSON or SARIF
./safety-web check --format json src/
./safety-web check --format sarif src/

# only show trustworthy findings
./safety-web check --ignore-low-confidence src/

# apply canonical fixes (innerHTML -> textContent for plain-text literals)
./safety-web fix src/

# run as a language server (used by the editor extension)
./safety-web lsp
```

Exit codes: `0` clean, `1` findings, `2` internal error. Findings can be
suppressed with `--exemptions exemptions.json` (a checked-in
`{ "rule-name": ["glob/**"] }` allowlist).

### IDE integration

`editors/vscode-safety-web` is a ~80-line launcher that connects VS Code to
`safety-web lsp` over stdio. Diagnostics update on open/change/save; high
confidence shows as errors, low as warnings.

## npm corpus scanner

`cmd/npmscan` ranks popular packages by live weekly downloads, optionally
expands to their dependencies, downloads and extracts the tarballs, and runs
the rule set type-aware over each, aggregating by rule and confidence.

```sh
cd rules && go run ./cmd/npmscan -n 100 -deps -out scan-results.json
```

See [`docs/npm-scan-findings.md`](docs/npm-scan-findings.md) for an analysis of
a run over the top 100 packages and their dependencies.

## Build & test

```sh
go test ./...            # core library + engine
cd rules && go test ./...   # rules + integration tests
```

Tests build real typed programs (loading tsgo's bundled DOM/ESNext libs), so
the snapshot fixtures and integration tests exercise the same type-aware path
as production.
