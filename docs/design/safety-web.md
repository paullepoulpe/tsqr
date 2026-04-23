# Safety-web

Safety-web is a downstream consumer of tsqr that enforces safe web APIs across TypeScript / JavaScript / Closure codebases — the successor to the `eslint-plugin-safety-web` ESLint plugin. tsqr is the system-agnostic framework; safety-web is the opinionated rule set + distribution that runs those rules against real codebases.

This doc covers how safety-web's code and releases are organized. For safety-web's IDE integration story, see [ide-integration.md](ide-integration.md).

## Repo layout

### Long-run: separate repo

Safety-web lives in its own repository, consuming tsqr as a normal Go-module dependency. The split reflects the different audiences (tsqr: rule authors building custom rules; safety-web: application teams running a curated rule set), enables independent release cadences, and avoids coupling tsqr's framework versioning to safety-web's application versioning.

```
safety-web/                              # separate repository
├── go.mod                               # module github.com/.../safety-web; requires tsqr
├── cmd/safety-web/                      # CLI entry point (main package, one binary)
├── rules/                               # per-rule packages
│   ├── ban_innerhtml/
│   ├── ban_eval/
│   └── ...
├── internal/                            # shared helpers (global_bans, import_bans, etc.)
├── npm/                                 # npm distribution wrapper (see ide-integration.md)
└── testdata/                            # integration-level fixtures, if any
```

Rule-level test fixtures live next to their rule packages (`rules/<rule>/testdata/`) per [testing.md](testing.md).

### Transient: sibling module in the tsqr repo

While tsqr core is still stabilizing, safety-web lives as a sibling Go module *inside* the tsqr repo at `rules/safety_web/` with its own `go.mod`. This lets changes to the tsqr engine be validated against safety-web rules in the same PR — which is valuable while the engine's contracts are unproven.

The CLI `main` package during this period lives at `cmd/safety-web/` in the tsqr repo (still a standalone binary, still built from its own `go.mod` via the `rules/` module). Monorepo CI builds both.

The split happens once tsqr's core API is stable (targeting post-v1). Because safety-web already has its own Go module boundary, the split is mostly a `git filter-branch` + import-path rename + npm-publish pipeline setup.

## Distribution

Per [ide-integration.md](ide-integration.md), the same binary serves both CLI and LSP roles (`safety-web [args...]` for CLI use, `safety-web --lsp` for LSP over stdio). Two distribution channels:

- **npm** — primary. Platform-specific Go binaries published as optional dependencies, with a thin JS launcher in the main package detecting the platform. Pattern follows esbuild / Biome / oxlint. `npm install --save-dev @google/safety-web` (or whatever the namespace turns out to be).
- **Go install / GitHub releases** — for Go developers and non-npm workflows. `go install github.com/.../safety-web/cmd/safety-web@latest` after the split.

## Versioning

Safety-web versions independently of tsqr. The tsqr dependency is pinned in safety-web's `go.mod`; each safety-web release selects which tsqr version to consume. Breaking changes in tsqr core are absorbed by a coordinated safety-web release rather than forcing every downstream consumer to upgrade simultaneously.

## CLI shape

*(To be filled in — pending design discussion on subcommands vs flags, config-file format, rule enable/disable surface, how tsconfig paths and file patterns are specified.)*
