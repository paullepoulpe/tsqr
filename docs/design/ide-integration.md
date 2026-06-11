# IDE Integration

## Approach

Safety-web (and other tsqr-based rule sets) integrate with IDEs via a **standalone LSP server** built into the CLI binary. The binary is distributed as an **npm package** wrapping platform-specific Go binaries.

## Architecture

```
safety-web --lsp    (Go binary, LSP over stdio)
    ↕
VS Code extension   (thin launcher, no logic)
    ↕
Editor UI           (diagnostics, code actions)
```

The LSP server runs as a separate language server alongside tsgo's own LSP server. Editors like VS Code support multiple language servers for the same file type.

### LSP Server

Built into the CLI binary (e.g., `safety-web --lsp`). On `textDocument/didOpen` and `textDocument/didSave`:

1. Parse the file with tsgo
2. Run all registered rules
3. Push diagnostics via `textDocument/publishDiagnostics`
4. Expose fixes as LSP code actions

The Go LSP library `owenrumney/go-lsp` provides the protocol handling.

### Typed analysis in the LSP server

The LSP subcommand accepts the same `--tsconfig PATH` (repeatable) flags as `check` / `fix`; the editor extension forwards them from its settings. Per-file routing is identical to the runner's ([runner.md](runner.md) — "Typed Programs"): files covered by a loaded program get the full checker; uncovered files get the isolated single-file checker, so `WhenAvailable` rules degrade and `Always` rules skip.

This matters for safety-web specifically: its type-aware rules degrade to **pattern-only matching** without types (see [safety-web.md](safety-web.md) — `CouldBe`), which is the highest-false-positive mode — and the IDE is the surface where noise is most costly. Degraded-mode findings are reported low-confidence and published with `DiagnosticSeverity.Warning` (high-confidence findings are `Error`), so untyped IDE sessions degrade to softer signals rather than a wall of errors. Running the LSP without `--tsconfig` is supported but is explicitly a degraded mode; the extension's documentation should steer users toward configuring it.

**Program freshness (v1).** Typed programs are loaded once at server startup from the given tsconfigs. `didOpen` / `didSave` re-analyze the saved file against that snapshot; cross-file type changes between saves can therefore be stale until the next program load. This is accepted for v1 — diagnostics refresh on save, and a server restart picks up structural changes (new files, tsconfig edits). Incremental program invalidation is deferred until the basic loop proves out.

### VS Code Extension

A thin extension that:
- Locates the `safety-web` binary (from `node_modules/.bin/` or a global install)
- Launches it with `--lsp` over stdio
- Uses `vscode-languageclient` to connect

No linting logic in the extension itself — it's purely a launcher.

## Distribution

### npm package

The primary distribution channel. Wraps platform-specific Go binaries, following the pattern used by esbuild, Biome, and oxlint:

```bash
npm install --save-dev @google/safety-web
```

(Namespace per [safety-web.md](safety-web.md) — final scope TBD.)

- Platform-specific binaries published as optional dependencies (e.g., `@google/safety-web-darwin-arm64`)
- A thin JS wrapper in the main package detects the platform and delegates to the correct binary
- Pins the tool version per-project via `package.json`
- Works in CI without extra setup

### Other channels

- `go install` for Go developers
- GitHub releases with prebuilt binaries
- VS Code extension can bundle the binary directly (like Biome's extension)

## Why This Approach

- **No tsgo modification needed**: tsgo's LSP has no plugin mechanism. Running a separate LSP server avoids forking.
- **Editor-agnostic**: LSP works in VS Code, Neovim, Helix, Zed, JetBrains (with LSP plugin), and any other LSP-capable editor.
- **Fits JS/TS workflows**: npm distribution is how the ecosystem expects to install dev tools.
- **Minimal extension code**: The VS Code extension is just a launcher (~50 lines), not a maintenance burden.
- **golangci-lint-langserver is prior art**: ~250 lines of Go wrapping a CLI linter as an LSP server, proven approach.
