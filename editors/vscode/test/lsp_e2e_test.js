"use strict";

const assert = require("assert");
const crypto = require("crypto");
const fs = require("fs");
const os = require("os");
const path = require("path");
const { pathToFileURL } = require("url");

const {
  getReleaseAssetName,
  parseChecksumForAsset,
  verifySha256,
  resolveBinary,
} = require("../src/binaryManager");
const { EngoLspClient } = require("../src/lspClient");

async function testBinaryManager(engoBin) {
  assert.strictEqual(getReleaseAssetName("linux", "x64"), "engo-linux-amd64");
  assert.strictEqual(getReleaseAssetName("linux", "arm64"), "engo-linux-arm64");
  assert.strictEqual(getReleaseAssetName("darwin", "arm64"), "engo-darwin-arm64");
  assert.strictEqual(getReleaseAssetName("win32", "x64"), "engo-windows-amd64.exe");
  assert.strictEqual(getReleaseAssetName("freebsd", "x64"), null);

  const sample = Buffer.from("hello engo release");
  const digest = crypto.createHash("sha256").update(sample).digest("hex");
  const checksums = `${digest}  engo-linux-amd64\n0000000000000000000000000000000000000000000000000000000000000000  other\n`;
  assert.strictEqual(parseChecksumForAsset(checksums, "engo-linux-amd64"), digest);
  assert.strictEqual(verifySha256(sample, digest), true);
  assert.strictEqual(verifySha256(Buffer.from("tampered"), digest), false);

  const found = resolveBinary(engoBin, null);
  assert.ok(found && found.path === engoBin && found.source === "setting");
  console.log("[PASS] binaryManager unit tests");
}

async function testLspEndToEnd(engoBin) {
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "engo-ext-e2e-"));
  const helperPath = path.join(tmpDir, "helper.eng");
  const mainPath = path.join(tmpDir, "main.eng");
  fs.writeFileSync(
    helperPath,
    'define shout with msg.\n  give back msg plus "!".\nend define.\n',
    "utf8"
  );

  const mainSource = [
    'use "helper.eng".',
    'use "math".',
    "create variable named answer set to call math.sqrt with 144.",
    'show call shout with "hi".',
    "",
  ].join("\n");
  fs.writeFileSync(mainPath, mainSource, "utf8");

  const mainUri = pathToFileURL(mainPath).toString();
  const helperUri = pathToFileURL(helperPath).toString();

  const receivedDiags = [];
  let diagResolver = null;
  const waitForDiag = () =>
    new Promise((resolve) => {
      diagResolver = resolve;
    });

  const client = new EngoLspClient(engoBin, {
    cwd: tmpDir,
    onDiagnostics: (uri, diags) => {
      receivedDiags.push({ uri, diags });
      if (diagResolver) {
        const r = diagResolver;
        diagResolver = null;
        r({ uri, diags });
      }
    },
  });

  try {
    const info = await client.start(pathToFileURL(tmpDir).toString());
    assert.strictEqual(info.name, "engo-lsp");
    console.log(`[PASS] LSP initialize (${info.name} ${info.version})`);

    // 1. Open valid file -> 0 diagnostics
    const p1 = waitForDiag();
    client.didOpen(mainUri, mainSource, 1);
    const d1 = await p1;
    assert.strictEqual(d1.uri, mainUri);
    assert.strictEqual(d1.diags.length, 0);
    console.log("[PASS] LSP didOpen clean diagnostics (0 errors)");

    // 2. Hover on stdlib builtin `math.sqrt`
    const hBuiltin = await client.hover(mainUri, 2, 43);
    assert.ok(hBuiltin && hBuiltin.contents && hBuiltin.contents.value.includes("math.sqrt"));
    console.log("[PASS] LSP hover on stdlib builtin");

    // 3. Hover on imported function `shout`
    const hImport = await client.hover(mainUri, 3, 12);
    assert.ok(hImport && hImport.contents && hImport.contents.value.includes("helper.eng"));
    console.log("[PASS] LSP hover on imported symbol");

    // 4. Cross-module Go-to-Definition on `shout`
    const def = await client.definition(mainUri, 3, 12);
    assert.ok(def && def.uri === helperUri && def.range.start.line === 0);
    console.log("[PASS] LSP cross-module go-to-definition");

    // 5. Completion on dotted stdlib `math.` and imported `sho`
    const pMath = waitForDiag();
    client.didChange(mainUri, 'use "math".\nshow call math.', 2);
    await pMath;
    const comp = await client.completion(mainUri, 1, 15);
    assert.ok(Array.isArray(comp) && comp.some((i) => i.label === "math.sqrt"));
    console.log(`[PASS] LSP completion (${comp.length} math.* candidates)`);

    // 6. Diagnostics on broken syntax
    const pErr = waitForDiag();
    client.didChange(mainUri, "check if true.\n  show 1\n", 3);
    const dErr = await pErr;
    assert.ok(dErr.diags.length > 0);
    console.log(`[PASS] LSP live syntax diagnostics (${dErr.diags.length} diagnostic)`);

    // 7. Document symbols on valid file
    const pValid = waitForDiag();
    client.didChange(mainUri, mainSource, 4);
    await pValid;
    const syms = await client.documentSymbol(mainUri);
    assert.ok(Array.isArray(syms) && syms.some((s) => s.name === "answer"));
    console.log(`[PASS] LSP documentSymbol (${syms.length} symbols)`);

    await client.stop();
    console.log("[PASS] LSP shutdown/exit clean");
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
}

(async () => {
  const engoBin = process.argv[2];
  if (!engoBin) {
    console.error("Usage: node test/lsp_e2e_test.js /path/to/engo");
    process.exit(2);
  }
  await testBinaryManager(engoBin);
  await testLspEndToEnd(engoBin);
  console.log("ALL EXTENSION E2E TESTS PASSED!");
})().catch((err) => {
  console.error("TEST FAILED:", err);
  process.exit(1);
});
