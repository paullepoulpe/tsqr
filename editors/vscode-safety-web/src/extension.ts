import * as fs from "fs";
import * as path from "path";
import * as vscode from "vscode";
import {
  LanguageClient,
  LanguageClientOptions,
  ServerOptions,
  TransportKind,
} from "vscode-languageclient/node";

let client: LanguageClient | undefined;

export function activate(context: vscode.ExtensionContext) {
  const bin = resolveServer();
  if (!bin) {
    vscode.window.showErrorMessage(
      "safety-web: could not find the `safety-web` binary. Install it (npm i -D @safety-web/cli or go install) or set safety-web.serverPath."
    );
    return;
  }

  const cfg = vscode.workspace.getConfiguration("safety-web");
  const args = ["lsp"];
  for (const tsconfig of cfg.get<string[]>("tsconfig", [])) {
    args.push("--tsconfig", tsconfig);
  }

  // The server speaks LSP over stdio.
  const serverOptions: ServerOptions = {
    run: { command: bin, args, transport: TransportKind.stdio },
    debug: { command: bin, args, transport: TransportKind.stdio },
  };

  const clientOptions: LanguageClientOptions = {
    documentSelector: [
      { scheme: "file", language: "typescript" },
      { scheme: "file", language: "typescriptreact" },
      { scheme: "file", language: "javascript" },
      { scheme: "file", language: "javascriptreact" },
    ],
  };

  client = new LanguageClient(
    "safety-web",
    "safety-web",
    serverOptions,
    clientOptions
  );
  context.subscriptions.push(client);
  client.start();
}

export function deactivate(): Thenable<void> | undefined {
  return client?.stop();
}

// resolveServer finds the safety-web binary from settings, the workspace's
// node_modules/.bin, or PATH.
function resolveServer(): string | undefined {
  const configured = vscode.workspace
    .getConfiguration("safety-web")
    .get<string>("serverPath");
  if (configured && fs.existsSync(configured)) {
    return configured;
  }

  const exe = process.platform === "win32" ? "safety-web.exe" : "safety-web";
  for (const folder of vscode.workspace.workspaceFolders ?? []) {
    const candidate = path.join(folder.uri.fsPath, "node_modules", ".bin", exe);
    if (fs.existsSync(candidate)) {
      return candidate;
    }
  }

  // Fall back to PATH (let the OS resolve it).
  return exe;
}
