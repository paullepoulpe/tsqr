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

The CLI is **subcommand-based** — each mode has its own verb, flags, and help text. LSP is its own subcommand rather than a flag because it's a completely different protocol (JSON-RPC over stdio, not a human-facing mode).

### Subcommands

| Subcommand | Purpose |
|---|---|
| `safety-web check [files...]` | Lint. Reports diagnostics to stdout; exits non-zero if any are found. Default behavior for "just run the rules and tell me what's wrong." |
| `safety-web fix [files...]` | Apply canonical fixes in-place. `--dry-run` emits a unified diff instead of writing. |
| `safety-web lsp` | Run as an LSP server over stdio. Takes no file arguments. See [ide-integration.md](ide-integration.md). |
| `safety-web version` | Print version info (safety-web version, embedded tsqr version, git commit). |

No implicit default subcommand — `safety-web` with no verb prints a usage summary. This avoids the ambiguity of "did the user mean `check` or was it a mistake?" and makes CI logs unambiguous.

A `safety-web init` subcommand that scaffolds a config file is plausible but deferred until there's a concrete config shape worth scaffolding.

### Shared flags across subcommands

| Flag | Meaning | Applies to |
|---|---|---|
| `--tsconfig PATH` (repeatable) | Typed program(s) to load. Forwarded to `runner.RunOptions.TsconfigPaths`. | `check`, `fix` |
| `--config PATH` | Override config file location (default: auto-discover from project root). | `check`, `fix`, `lsp` |
| `--format FORMAT` | Output format for diagnostics: `text` (default, human-readable), `json`, `sarif`. | `check`, `fix` (fix uses `text` unless overridden) |
| `--silent-untyped` | Suppress `Always`-rule skip notices (per [runner.md](runner.md)). | `check`, `fix` |

### Exit codes

- `0` — no diagnostics, or fixes applied successfully.
- `1` — diagnostics found (`check`); unapplied conflicts or unrecoverable fix failures (`fix`).
- `2` — internal error (bad config, unloadable tsconfig, etc.). Matches the runner's "fatal setup conditions" return from `Runner.Run`.

### File selection

Positional arguments are explicit file paths (or globs, if we want to support them at the CLI level). When no positional arguments are given, the tool falls back to the config file's patterns or autosearch. Details below are pending the config-file discussion.
