"use strict";

const cp = require("child_process");

const HEADER_DELIMITER = Buffer.from("\r\n\r\n", "ascii");

/**
 * Zero-dependency JSON-RPC 2.0 stdio LSP client for `engo lsp`.
 */
class EngoLspClient {
  constructor(executablePath, options = {}) {
    this.executablePath = executablePath;
    this.cwd = options.cwd || undefined;
    this.onDiagnostics = options.onDiagnostics || (() => {});
    this.onLog = options.onLog || (() => {});
    this.onExit = options.onExit || (() => {});

    this.proc = null;
    this.nextId = 1;
    this.pending = new Map();
    this.buffer = Buffer.alloc(0);
    this.serverInfo = null;
    this.capabilities = null;
    this.stopped = false;
  }

  get isRunning() {
    return Boolean(this.proc && !this.proc.killed && this.proc.exitCode === null);
  }

  async start(rootUri) {
    if (this.isRunning) return this.serverInfo;
    this.stopped = false;
    this.buffer = Buffer.alloc(0);

    this.proc = cp.spawn(this.executablePath, ["lsp"], {
      cwd: this.cwd,
      stdio: ["pipe", "pipe", "pipe"],
      windowsHide: true,
    });

    this.proc.stdout.on("data", (chunk) => this._onData(chunk));
    this.proc.stderr.on("data", (chunk) => {
      this.onLog(`[stderr] ${chunk.toString("utf8").trimEnd()}`);
    });
    this.proc.on("error", (err) => {
      this._rejectAll(err);
      this.onLog(`[error] ${err.message}`);
    });
    this.proc.on("exit", (code, signal) => {
      const err = new Error(`engo lsp exited (code=${code}, signal=${signal})`);
      this._rejectAll(err);
      this.proc = null;
      if (!this.stopped) {
        this.onExit(code, signal);
      }
    });

    const initResult = await this.request("initialize", {
      processId: process.pid,
      rootUri: rootUri || null,
      capabilities: {
        textDocument: {
          synchronization: { didSave: true },
          completion: { completionItem: { snippetSupport: false } },
          hover: { contentFormat: ["markdown", "plaintext"] },
          definition: { linkSupport: false },
          documentSymbol: { hierarchicalDocumentSymbolSupport: false },
          publishDiagnostics: {},
        },
      },
    });

    this.serverInfo = (initResult && initResult.serverInfo) || { name: "engo-lsp" };
    this.capabilities = (initResult && initResult.capabilities) || {};
    this.notify("initialized", {});
    return this.serverInfo;
  }

  async stop() {
    this.stopped = true;
    const proc = this.proc;
    if (!proc) return;
    try {
      await Promise.race([
        this.request("shutdown", null),
        new Promise((resolve) => setTimeout(resolve, 1000)),
      ]);
      this.notify("exit", null);
    } catch (_) {
      // Ignore shutdown errors when stopping
    }
    setTimeout(() => {
      try {
        if (proc.exitCode === null) proc.kill();
      } catch (_) {}
    }, 300);
    this.proc = null;
  }

  didOpen(uri, text, version = 1) {
    this.notify("textDocument/didOpen", {
      textDocument: { uri, languageId: "engo", version, text },
    });
  }

  didChange(uri, text, version = 1) {
    this.notify("textDocument/didChange", {
      textDocument: { uri, version },
      contentChanges: [{ text }],
    });
  }

  didSave(uri) {
    this.notify("textDocument/didSave", {
      textDocument: { uri },
    });
  }

  didClose(uri) {
    this.notify("textDocument/didClose", {
      textDocument: { uri },
    });
  }

  hover(uri, line, character) {
    return this.request("textDocument/hover", {
      textDocument: { uri },
      position: { line, character },
    });
  }

  completion(uri, line, character) {
    return this.request("textDocument/completion", {
      textDocument: { uri },
      position: { line, character },
    });
  }

  definition(uri, line, character) {
    return this.request("textDocument/definition", {
      textDocument: { uri },
      position: { line, character },
    });
  }

  documentSymbol(uri) {
    return this.request("textDocument/documentSymbol", {
      textDocument: { uri },
    });
  }

  notify(method, params) {
    if (!this.isRunning) return;
    const payload = { jsonrpc: "2.0", method };
    if (params !== undefined) payload.params = params;
    this._send(payload);
  }

  request(method, params, timeoutMs = 8000) {
    if (!this.isRunning) {
      return Promise.reject(new Error("engo lsp is not running"));
    }
    const id = this.nextId++;
    const payload = { jsonrpc: "2.0", id, method };
    if (params !== undefined) payload.params = params;

    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        if (this.pending.delete(id)) {
          reject(new Error(`LSP request '${method}' timed out after ${timeoutMs}ms`));
        }
      }, timeoutMs);

      this.pending.set(id, {
        resolve: (val) => {
          clearTimeout(timer);
          resolve(val);
        },
        reject: (err) => {
          clearTimeout(timer);
          reject(err);
        },
      });

      try {
        this._send(payload);
      } catch (err) {
        clearTimeout(timer);
        this.pending.delete(id);
        reject(err);
      }
    });
  }

  _send(msg) {
    const body = Buffer.from(JSON.stringify(msg), "utf8");
    const header = Buffer.from(`Content-Length: ${body.length}\r\n\r\n`, "ascii");
    this.proc.stdin.write(Buffer.concat([header, body]));
  }

  _onData(chunk) {
    this.buffer = Buffer.concat([this.buffer, chunk]);
    while (true) {
      const headerEnd = this.buffer.indexOf(HEADER_DELIMITER);
      if (headerEnd === -1) return;

      const headerStr = this.buffer.slice(0, headerEnd).toString("ascii");
      const match = headerStr.match(/Content-Length:\s*(\d+)/i);
      if (!match) {
        // Discard malformed header up to delimiter
        this.buffer = this.buffer.slice(headerEnd + HEADER_DELIMITER.length);
        continue;
      }

      const contentLength = parseInt(match[1], 10);
      const bodyStart = headerEnd + HEADER_DELIMITER.length;
      if (this.buffer.length < bodyStart + contentLength) {
        return; // Wait for more bytes
      }

      const bodyStr = this.buffer
        .slice(bodyStart, bodyStart + contentLength)
        .toString("utf8");
      this.buffer = this.buffer.slice(bodyStart + contentLength);

      let msg;
      try {
        msg = JSON.parse(bodyStr);
      } catch (err) {
        this.onLog(`[parse error] ${err.message}`);
        continue;
      }
      this._handleMessage(msg);
    }
  }

  _handleMessage(msg) {
    if (msg && msg.id !== undefined && msg.id !== null && !msg.method) {
      const entry = this.pending.get(msg.id);
      if (!entry) return;
      this.pending.delete(msg.id);
      if (msg.error) {
        entry.reject(new Error(msg.error.message || JSON.stringify(msg.error)));
      } else {
        entry.resolve(msg.result);
      }
      return;
    }

    if (msg && msg.method === "textDocument/publishDiagnostics" && msg.params) {
      this.onDiagnostics(msg.params.uri, msg.params.diagnostics || []);
    }
  }

  _rejectAll(err) {
    for (const entry of this.pending.values()) {
      entry.reject(err);
    }
    this.pending.clear();
  }
}

module.exports = { EngoLspClient };
