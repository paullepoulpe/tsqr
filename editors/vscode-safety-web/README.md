# safety-web for VS Code

A thin VS Code extension that runs the [`safety-web`](../../rules/cmd/safety-web)
language server to flag unsafe web APIs (XSS sinks) in TypeScript and
JavaScript as you type.

All linting logic lives in the Go binary; this extension is just a launcher
(~80 lines). It connects to `safety-web lsp` over stdio using
`vscode-languageclient`.

## How it works

```
VS Code  ──spawns──▶  safety-web lsp   (Go binary, LSP over stdio)
   ▲                        │
   └──── diagnostics ◀───────┘
```

On open / change / save, the server type-checks the document (DOM + ESNext
libs) and publishes diagnostics:

- **Errors** — high-confidence findings: the receiver type was confirmed (e.g.
  a real `Element#innerHTML` assignment) or the sink is unambiguous (`eval`,
  `new Function`).
- **Warnings** — low-confidence findings: matched by pattern but types could
  not confirm the receiver (no type info available). Pass `--tsconfig` for
  precision.

## Configuration

| Setting | Meaning |
|---|---|
| `safety-web.serverPath` | Path to the `safety-web` binary. Defaults to `node_modules/.bin/safety-web`, then `PATH`. |
| `safety-web.tsconfig` | tsconfig paths forwarded to the server for type-aware checking. |

## Build

```sh
npm install
npm run compile
```

Then launch the Extension Development Host (F5) from VS Code.

> Note: this launcher is provided as the reference IDE integration. The server
> itself (`safety-web lsp`) is exercised by automated tests; the extension
> wiring is standard `vscode-languageclient` boilerplate.
