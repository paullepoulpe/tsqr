# safety-web across popular npm packages

This is an analysis of running the safety-web rule set, **type-aware**, over the
top 100 npm packages by weekly downloads plus their direct dependencies. It was
produced by [`rules/cmd/npmscan`](../rules/cmd/npmscan).

## Method

- **Corpus.** A broad seed of well-known packages was ranked by live weekly
  download counts (npm downloads API); the top 100 were taken and expanded with
  their direct production dependencies. Final set: **331 packages** (100 top +
  231 dependencies), **6,478 source files** (`.js/.ts/.mjs/.cjs/...`, excluding
  `.d.ts`, `*.min.js`, and test/example directories; ≤200 files and ≤256 KB per
  file).
- **Analysis.** Each package was type-checked with tsgo (bundled DOM + ESNext
  libs, `allowJs`) and the full rule set was run. A finding is **high
  confidence** when the checker confirmed the receiver is the banned type (or a
  subtype), and **low confidence** when it matched by pattern but types could
  not confirm it (`any`-typed receiver, no DOM lib, untyped position).
- 0 packages errored; the scan is reproducible via
  `npmscan -n 100 -deps -out scan-results.json`.

## Headline result

| | count |
|---|---|
| Total pattern matches | **1,599** |
| High confidence (type-confirmed) | **57** |
| Low confidence (unconfirmed) | **1,542** |
| Packages with any finding | 88 |
| Packages with a high-confidence finding | **17** |

**Types remove 96% of the noise.** A purely syntactic linter would surface all
1,599 matches as roughly equal alarms. The type checker confirms only 57 of
them and demotes the other 1,542 to warnings — turning an untriageable wall into
a 57-item list across 17 packages.

The single most important data point: **`document.write` matched 564 times and
not one was a real DOM `Document`.** Every match was a Node stream, a parser, or
an `any`-typed receiver. A name-based linter reports 564 "Document#write XSS"
errors here; the type-aware one reports **zero** errors and 564 warnings.

## What the high-confidence findings actually are

The 57 confirmed findings are **not vulnerabilities** — they are legitimate uses
of powerful APIs, which is exactly what you'd expect from vetted, popular
packages. The value is that the list is small enough to eyeball and conclude
that.

**`new Function` — 50 of 57 (88%).** Dynamic code generation, concentrated in:

- *Template engines*: `ejs`, `pug`, `pug-runtime`, `handlebars`, `@vue/compiler-dom`, `@vue/server-renderer`, `vue` — compile templates to functions.
- *Promise / control-flow libs*: `bluebird` — generates optimized closures.
- *Minifiers / build tooling*: `uglify-js`, `terser-webpack-plugin`, `tapable`.
- *Utilities*: `underscore` (`_.template`), `qs`, `d3-dsv`, `depd`, `abort-controller`, `@asamuzakjp/dom-selector`.

The takeaway: the most common "dangerous" construct in the popular npm surface
is **metaprogramming**, used deliberately for performance and codegen — not XSS.
A security policy that bans `new Function` must treat these as known-and-allowed
(the exemption-file mechanism exists for exactly this).

**`eval` — 3.** All in `bluebird`, feature-detecting language support. Benign.

**Real DOM sinks — 4.** Only two packages, both of which *should* touch these:

- `dompurify`: `documentElement.innerHTML = dirtyPayload` and
  `DOMParser#parseFromString` — the core of an HTML **sanitizer**.
- `zrender` (the renderer under ECharts): `root.innerHTML = ''` to clear a
  container.

That real, type-confirmed DOM XSS sinks are this rare in the top-of-ecosystem is
itself the finding: most popular packages are Node/build tooling, and the few
that manipulate the DOM do so in libraries built to manage it safely.

**Dependencies matter.** 19 of 57 high-confidence findings (and several whole
packages: `@vue/compiler-dom`, `uglify-js`, `zrender`, `d3-dsv`, `pug-runtime`,
`abort-controller`, `depd`) are in *transitive* dependencies, not the top-100
themselves. Scanning only direct dependencies would miss where most codegen
lives.

## The low-confidence tail, and why it's not noise to be deleted

The 1,542 low-confidence matches are dominated by generic method/property names
on receivers types couldn't pin down:

| rule | low-confidence matches |
|---|---|
| `ban-document-write-calls` (`.write`) | 564 |
| `ban-script-content-assignments` (`.text`/`.textContent`/`.innerText`) | 212 |
| `ban-script-appendchild-calls` (`.appendChild`) | 197 |
| `ban-object-data-assignments` (`.data`) | 183 |
| `ban-element-setattribute` (`.setAttribute`) | 136 |
| `ban-element-innerhtml-assignments` (`.innerHTML`) | 72 |

These are overwhelmingly **non-DOM**: stream/socket `.write`, AST-node
`.appendChild`, config-object `.data`, parser `.text`. They are low confidence
because tsgo could not resolve the receiver to a DOM type — most often because
`@types/node` and project `@types/*` are not part of an ad-hoc scan, so Node and
library receivers are `any`.

This is the right behavior for a scan, and it points at how to drive these to
zero in a real project: **run with the project's `tsconfig`.** In-repo, a
package's own types are present, `process.stdout` is a `WriteStream`, the parser
is a `Parser`, and these matches either become confirmed (rare) or disappear.
The low-confidence bucket is a measure of *missing type context*, not of risk.

## Why the precision work mattered

An earlier pass used bidirectional assignability for the receiver check
("receiver could be `T`"). On this corpus it produced **5 high-confidence
`document.write` findings that were all false positives** — `parser.write`,
`process.stdout.write` — because `Document` is structurally assignable to any
`{ write(...): void }`, and `any`-typed receivers slipped through as "typed."

Tightening `CouldBe` to require **forward, non-`any`** assignability (the
receiver genuinely *is-a* `T`) removed those false positives without losing a
single real sink: `Document.write` still confirms, a concrete `Parser.write` is
filtered out entirely, and an `any` receiver is reported low. High confidence
now means what it says.

## Bottom line

- Type information converts 1,599 raw matches into **57 trustworthy findings**,
  a 96% reduction in triage load.
- Of those 57, **~53 are legitimate codegen/`eval`** in template engines,
  minifiers, and promise libraries, and **~4 are real DOM sinks** in a sanitizer
  and a renderer — i.e. effectively **no latent XSS vulnerabilities** in the
  popular surface, which is the reassuring-but-only-checkable-with-types result.
- The findings that matter for a consuming team are almost all **policy
  decisions about transitive dependencies that use `new Function`**, which is
  what the exemption mechanism is designed to manage.
- The low-confidence tail is a direct readout of **missing type context**;
  pointing the tool at a project's `tsconfig` is what collapses it.
