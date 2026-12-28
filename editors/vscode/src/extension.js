"use strict";

const cp = require("child_process");
const fs = require("fs");
const os = require("os");
const path = require("path");
const vscode = require("vscode");

const {
  resolveBinary,
  getBinaryVersion,
  downloadLatestBinary,
} = require("./binaryManager");
const { EngoLspClient } = require("./lspClient");

const DOCUMENT_SELECTOR = { language: "engo" };

let client = null;
let resolvedExe = null;
let diagnostics = null;
let outputChannel = null;
let statusBarItem = null;
let crashCount = 0;
let installPromptShown = false;

function toVsRange(r) {
  if (!r || !r.start || !r.end) {
    return new vscode.Range(0, 0, 0, 0);
  }
  return new vscode.Range(
    new vscode.Position(r.start.line || 0, r.start.character || 0),
    new vscode.Position(r.end.line || 0, r.end.character || 0)
  );
}

function toVsSeverity(sev) {
  switch (sev) {
    case 1:
      return vscode.DiagnosticSeverity.Error;
    case 2:
      return vscode.DiagnosticSeverity.Warning;
    case 3:
      return vscode.DiagnosticSeverity.Information;
    case 4:
      return vscode.DiagnosticSeverity.Hint;
    default:
      return vscode.DiagnosticSeverity.Error;
  }
}

function toVsCompletionKind(kind) {
  switch (kind) {
    case 3:
      return vscode.CompletionItemKind.Function;
    case 6:
      return vscode.CompletionItemKind.Variable;
    case 9:
      return vscode.CompletionItemKind.Module;
    case 14:
      return vscode.CompletionItemKind.Keyword;
    default:
      return vscode.CompletionItemKind.Text;
  }
}

function toVsSymbolKind(kind) {
  switch (kind) {
    case 12:
      return vscode.SymbolKind.Function;
    case 13:
      return vscode.SymbolKind.Variable;
    default:
      return vscode.SymbolKind.Variable;
  }
}

function getConfig() {
  return vscode.workspace.getConfiguration("engo");
}

function log(msg) {
  if (outputChannel) {
    outputChannel.appendLine(`[engo] ${msg}`);
  }
}

function updateStatusBar(state, detail) {
  if (!statusBarItem) return;
  if (state === "running") {
    statusBarItem.text = `$(code) Engo ${detail || ""}`.trim();
    statusBarItem.tooltip = `Engo Language Server active (${resolvedExe || "engo"}). Click to restart or update.`;
    statusBarItem.command = "engo.restartServer";
    statusBarItem.show();
  } else if (state === "missing") {
    statusBarItem.text = "$(cloud-download) Engo: Install CLI";
    statusBarItem.tooltip = "Engo CLI not found. Click to download the latest GitHub Release for LSP, formatting, and running scripts.";
    statusBarItem.command = "engo.installBinary";
    statusBarItem.show();
  } else {
    statusBarItem.text = "$(sync~spin) Engo: Starting...";
    statusBarItem.tooltip = detail || "Starting Engo Language Server";
    statusBarItem.command = undefined;
    statusBarItem.show();
  }
}

function syncOpenDocuments() {
  if (!client || !client.isRunning) return;
  for (const doc of vscode.workspace.textDocuments) {
    if (doc.languageId === "engo") {
      client.didOpen(doc.uri.toString(), doc.getText(), doc.version);
    }
  }
}

async function stopLanguageServer() {
  if (client) {
    const prev = client;
    client = null;
    await prev.stop();
  }
  if (diagnostics) {
    diagnostics.clear();
  }
}

async function startLanguageServer(context) {
  await stopLanguageServer();

  const cfg = getConfig();
  const storageDir = context.globalStorageUri ? context.globalStorageUri.fsPath : null;
  const found = resolveBinary(cfg.get("executablePath", ""), storageDir);

  if (!found) {
    resolvedExe = null;
    updateStatusBar("missing");
    if (cfg.get("autoPromptInstall", true) && !installPromptShown) {
      installPromptShown = true;
      const choice = await vscode.window.showInformationMessage(
        "Engo CLI was not found on PATH. Download the latest prebuilt Engo binary from GitHub Releases to enable diagnostics, completion, hover, go-to-definition, and formatting?",
        "Download Engo",
        "Configure Path",
        "Later"
      );
      if (choice === "Download Engo") {
        await runInstallBinary(context);
      } else if (choice === "Configure Path") {
        await vscode.commands.executeCommand("workbench.action.openSettings", "engo.executablePath");
      }
    }
    return;
  }

  resolvedExe = found.path;
  log(`Using engo binary (${found.source}): ${resolvedExe}`);

  if (!cfg.get("lsp.enable", true)) {
    const ver = await getBinaryVersion(resolvedExe);
    updateStatusBar("running", ver ? ver.replace(/^engo\s+/i, "") : "CLI");
    return;
  }

  updateStatusBar("starting");

  const folder = vscode.workspace.workspaceFolders && vscode.workspace.workspaceFolders[0];
  const rootUri = folder ? folder.uri.toString() : null;
  const cwd = folder ? folder.uri.fsPath : undefined;

  const lsp = new EngoLspClient(resolvedExe, {
    cwd,
    onLog: (line) => log(line),
    onDiagnostics: (uriStr, items) => {
      if (!diagnostics) return;
      try {
        const uri = vscode.Uri.parse(uriStr);
        const mapped = items.map((d) => {
          const diag = new vscode.Diagnostic(
            toVsRange(d.range),
            d.message || "Engo error",
            toVsSeverity(d.severity)
          );
          diag.source = d.source || "engo";
          return diag;
        });
        diagnostics.set(uri, mapped);
      } catch (err) {
        log(`Failed to publish diagnostics for ${uriStr}: ${err.message}`);
      }
    },
    onExit: (code, signal) => {
      log(`engo lsp stopped unexpectedly (code=${code}, signal=${signal})`);
      crashCount += 1;
      if (crashCount <= 3) {
        log("Attempting automatic restart of engo lsp...");
        setTimeout(() => {
          startLanguageServer(context).catch((e) => log(`Restart failed: ${e.message}`));
        }, 1000);
      } else {
        updateStatusBar("missing");
        vscode.window
          .showWarningMessage(
            "Engo Language Server crashed repeatedly. Check the 'Engo' Output channel for details.",
            "Restart Server"
          )
          .then((pick) => {
            if (pick === "Restart Server") {
              crashCount = 0;
              startLanguageServer(context);
            }
          });
      }
    },
  });

  try {
    const info = await lsp.start(rootUri);
    client = lsp;
    crashCount = 0;
    const versionLabel = info && info.version ? `v${String(info.version).replace(/^v/, "")}` : "LSP";
    log(`Engo LSP started (${info && info.name ? info.name : "engo-lsp"} ${versionLabel})`);
    updateStatusBar("running", versionLabel);
    syncOpenDocuments();
  } catch (err) {
    log(`Failed to start engo lsp: ${err.message}`);
    updateStatusBar("missing");
    vscode.window.showErrorMessage(`Could not start Engo Language Server: ${err.message}`);
  }
}

async function runInstallBinary(context) {
  const storageDir = context.globalStorageUri ? context.globalStorageUri.fsPath : null;
  if (!storageDir) {
    vscode.window.showErrorMessage("VS Code global storage path is unavailable.");
    return;
  }

  try {
    const installed = await vscode.window.withProgress(
      {
        location: vscode.ProgressLocation.Notification,
        title: "Installing Engo CLI",
        cancellable: false,
      },
      async (progress) => {
        return downloadLatestBinary(storageDir, (message) => {
          progress.report({ message });
          log(message);
        });
      }
    );

    vscode.window.showInformationMessage(
      `Installed Engo ${installed.tag} (${installed.asset}). Starting Engo Language Server...`
    );
    crashCount = 0;
    await startLanguageServer(context);
  } catch (err) {
    log(`Binary install failed: ${err.message}`);
    vscode.window.showErrorMessage(`Failed to download Engo CLI: ${err.message}`);
  }
}

function getCompletionReplaceRange(document, position) {
  const lineText = document.lineAt(position.line).text.slice(0, position.character);
  const match = lineText.match(/[A-Za-z0-9_.]+$/);
  if (!match) return undefined;
  const startChar = position.character - match[0].length;
  return new vscode.Range(position.line, startChar, position.line, position.character);
}

function formatWithCli(executablePath, sourceText) {
  return new Promise((resolve, reject) => {
    const tmpFile = path.join(
      os.tmpdir(),
      `engo-fmt-${process.pid}-${Date.now()}.eng`
    );
    try {
      fs.writeFileSync(tmpFile, sourceText, "utf8");
    } catch (err) {
      reject(err);
      return;
    }

    cp.execFile(
      executablePath,
      ["fmt", tmpFile],
      { timeout: 5000, maxBuffer: 10 * 1024 * 1024, windowsHide: true },
      (err, stdout, stderr) => {
        try {
          fs.unlinkSync(tmpFile);
        } catch (_) {}
        if (err) {
          reject(new Error((stderr || err.message || "engo fmt failed").trim()));
          return;
        }
        resolve(stdout);
      }
    );
  });
}

function getOrCreateTerminal() {
  const existing = vscode.window.terminals.find((t) => t.name === "Engo");
  return existing || vscode.window.createTerminal("Engo");
}

function quoteShellArg(arg) {
  if (/^[A-Za-z0-9_./:\\-]+$/.test(arg)) return arg;
  return `"${arg.replace(/"/g, '\\"')}"`;
}

async function ensureBinaryOrPrompt(context) {
  if (resolvedExe) return resolvedExe;
  const cfg = getConfig();
  const storageDir = context.globalStorageUri ? context.globalStorageUri.fsPath : null;
  const found = resolveBinary(cfg.get("executablePath", ""), storageDir);
  if (found) {
    resolvedExe = found.path;
    return resolvedExe;
  }
  const pick = await vscode.window.showWarningMessage(
    "Engo CLI binary is required for this command. Download the latest release now?",
    "Download Engo",
    "Cancel"
  );
  if (pick === "Download Engo") {
    await runInstallBinary(context);
    return resolvedExe;
  }
  return null;
}

function activate(context) {
  outputChannel = vscode.window.createOutputChannel("Engo");
  diagnostics = vscode.languages.createDiagnosticCollection("engo");
  statusBarItem = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Right, 100);

  context.subscriptions.push(outputChannel, diagnostics, statusBarItem);

  // Document sync listeners
  context.subscriptions.push(
    vscode.workspace.onDidOpenTextDocument((doc) => {
      if (doc.languageId === "engo" && client && client.isRunning) {
        client.didOpen(doc.uri.toString(), doc.getText(), doc.version);
      }
    }),
    vscode.workspace.onDidChangeTextDocument((e) => {
      if (e.document.languageId === "engo" && client && client.isRunning) {
        client.didChange(e.document.uri.toString(), e.document.getText(), e.document.version);
      }
    }),
    vscode.workspace.onDidSaveTextDocument((doc) => {
      if (doc.languageId === "engo" && client && client.isRunning) {
        client.didSave(doc.uri.toString());
      }
    }),
    vscode.workspace.onDidCloseTextDocument((doc) => {
      if (doc.languageId === "engo") {
        diagnostics.delete(doc.uri);
        if (client && client.isRunning) {
          client.didClose(doc.uri.toString());
        }
      }
    }),
    vscode.workspace.onDidChangeConfiguration((e) => {
      if (
        e.affectsConfiguration("engo.executablePath") ||
        e.affectsConfiguration("engo.lsp.enable")
      ) {
        crashCount = 0;
        startLanguageServer(context);
      }
    })
  );

  // Hover Provider (stdlib builtins, keywords, local & imported symbols)
  context.subscriptions.push(
    vscode.languages.registerHoverProvider(DOCUMENT_SELECTOR, {
      async provideHover(document, position) {
        if (!client || !client.isRunning) return null;
        try {
          const res = await client.hover(
            document.uri.toString(),
            position.line,
            position.character
          );
          if (!res || !res.contents) return null;
          const value =
            typeof res.contents === "string" ? res.contents : res.contents.value;
          if (!value) return null;
          const md = new vscode.MarkdownString(value);
          md.isTrusted = false;
          return new vscode.Hover(md);
        } catch (err) {
          log(`hover error: ${err.message}`);
          return null;
        }
      },
    })
  );

  // Completion Provider (context-aware, deterministic ranking, dotted module members)
  context.subscriptions.push(
    vscode.languages.registerCompletionItemProvider(
      DOCUMENT_SELECTOR,
      {
        async provideCompletionItems(document, position) {
          if (!client || !client.isRunning) return [];
          try {
            const res = await client.completion(
              document.uri.toString(),
              position.line,
              position.character
            );
            const rawItems = Array.isArray(res)
              ? res
              : res && Array.isArray(res.items)
              ? res.items
              : [];
            const replaceRange = getCompletionReplaceRange(document, position);
            return rawItems.map((item, idx) => {
              const ci = new vscode.CompletionItem(
                item.label,
                toVsCompletionKind(item.kind)
              );
              if (item.detail) ci.detail = item.detail;
              if (item.documentation) {
                ci.documentation = new vscode.MarkdownString(
                  typeof item.documentation === "string"
                    ? item.documentation
                    : item.documentation.value || ""
                );
              }
              if (replaceRange) {
                ci.range = replaceRange;
              }
              // Preserve deterministic server-side ranking
              ci.sortText = String(idx).padStart(5, "0");
              return ci;
            });
          } catch (err) {
            log(`completion error: ${err.message}`);
            return [];
          }
        },
      },
      ".",
      " "
    )
  );

  // Go-to-Definition Provider (local and cross-module via `use` imports)
  context.subscriptions.push(
    vscode.languages.registerDefinitionProvider(DOCUMENT_SELECTOR, {
      async provideDefinition(document, position) {
        if (!client || !client.isRunning) return null;
        try {
          const res = await client.definition(
            document.uri.toString(),
            position.line,
            position.character
          );
          if (!res) return null;
          const locs = Array.isArray(res) ? res : [res];
          return locs
            .filter((loc) => loc && loc.uri && loc.range)
            .map(
              (loc) =>
                new vscode.Location(vscode.Uri.parse(loc.uri), toVsRange(loc.range))
            );
        } catch (err) {
          log(`definition error: ${err.message}`);
          return null;
        }
      },
    })
  );

  // Document Symbol Provider (Outline view & Ctrl+Shift+O)
  context.subscriptions.push(
    vscode.languages.registerDocumentSymbolProvider(DOCUMENT_SELECTOR, {
      async provideDocumentSymbols(document) {
        if (!client || !client.isRunning) return [];
        try {
          const res = await client.documentSymbol(document.uri.toString());
          if (!Array.isArray(res)) return [];
          return res.map(
            (sym) =>
              new vscode.DocumentSymbol(
                sym.name,
                "",
                toVsSymbolKind(sym.kind),
                toVsRange(sym.range),
                toVsRange(sym.selectionRange || sym.range)
              )
          );
        } catch (err) {
          log(`documentSymbol error: ${err.message}`);
          return [];
        }
      },
    })
  );

  // Document Formatting Provider (`engo fmt`)
  context.subscriptions.push(
    vscode.languages.registerDocumentFormattingEditProvider(DOCUMENT_SELECTOR, {
      async provideDocumentFormattingEdits(document) {
        if (!resolvedExe) return [];
        try {
          const original = document.getText();
          const formatted = await formatWithCli(resolvedExe, original);
          if (formatted === original) return [];
          const fullRange = new vscode.Range(
            document.positionAt(0),
            document.positionAt(original.length)
          );
          return [vscode.TextEdit.replace(fullRange, formatted)];
        } catch (err) {
          log(`format error: ${err.message}`);
          return [];
        }
      },
    })
  );

  // Commands
  context.subscriptions.push(
    vscode.commands.registerCommand("engo.runFile", async () => {
      const editor = vscode.window.activeTextEditor;
      if (!editor || editor.document.languageId !== "engo") {
        vscode.window.showWarningMessage("Open an Engo (.eng) file to run.");
        return;
      }
      const exe = await ensureBinaryOrPrompt(context);
      if (!exe) return;
      await editor.document.save();
      const term = getOrCreateTerminal();
      term.show(true);
      term.sendText(`${quoteShellArg(exe)} run ${quoteShellArg(editor.document.fileName)}`);
    }),

    vscode.commands.registerCommand("engo.runTests", async () => {
      const exe = await ensureBinaryOrPrompt(context);
      if (!exe) return;
      const folder = vscode.workspace.workspaceFolders && vscode.workspace.workspaceFolders[0];
      const target = folder ? folder.uri.fsPath : ".";
      const term = getOrCreateTerminal();
      term.show(true);
      term.sendText(`${quoteShellArg(exe)} test ${quoteShellArg(target)}`);
    }),

    vscode.commands.registerCommand("engo.checkFile", async () => {
      const editor = vscode.window.activeTextEditor;
      if (!editor || editor.document.languageId !== "engo") {
        vscode.window.showWarningMessage("Open an Engo (.eng) file to check.");
        return;
      }
      const exe = await ensureBinaryOrPrompt(context);
      if (!exe) return;
      await editor.document.save();
      cp.execFile(
        exe,
        ["check", editor.document.fileName],
        { timeout: 10000, windowsHide: true },
        (err, stdout, stderr) => {
          outputChannel.show(true);
          if (err) {
            outputChannel.appendLine((stderr || stdout || err.message).trim());
            vscode.window.showErrorMessage("Engo check found errors. See the 'Engo' Output channel.");
          } else {
            outputChannel.appendLine(
              (stdout || `OK: ${path.basename(editor.document.fileName)}`).trim()
            );
            vscode.window.showInformationMessage(
              `Engo check passed: ${path.basename(editor.document.fileName)}`
            );
          }
        }
      );
    }),

    vscode.commands.registerCommand("engo.restartServer", async () => {
      crashCount = 0;
      await startLanguageServer(context);
    }),

    vscode.commands.registerCommand("engo.installBinary", async () => {
      await runInstallBinary(context);
    })
  );

  startLanguageServer(context);
}

async function deactivate() {
  await stopLanguageServer();
}

module.exports = { activate, deactivate };
