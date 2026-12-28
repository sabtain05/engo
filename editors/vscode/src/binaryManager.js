"use strict";

const crypto = require("crypto");
const cp = require("child_process");
const fs = require("fs");
const https = require("https");
const path = require("path");

const GITHUB_OWNER = "sabtain05";
const GITHUB_REPO = "engo";
const LATEST_RELEASE_API = `https://api.github.com/repos/${GITHUB_OWNER}/${GITHUB_REPO}/releases/latest`;
const USER_AGENT = "sa-developers-engo-language-vscode";

/**
 * Map Node.js (platform, arch) to the matching release asset filename
 * published by sabtain05/engo GitHub Releases.
 */
function getReleaseAssetName(platform = process.platform, arch = process.arch) {
  let goos;
  switch (platform) {
    case "linux":
      goos = "linux";
      break;
    case "darwin":
      goos = "darwin";
      break;
    case "win32":
      goos = "windows";
      break;
    default:
      return null;
  }

  let goarch;
  switch (arch) {
    case "x64":
      goarch = "amd64";
      break;
    case "arm64":
      goarch = "arm64";
      break;
    default:
      return null;
  }

  const ext = goos === "windows" ? ".exe" : "";
  return `engo-${goos}-${goarch}${ext}`;
}

function isExecutableFile(filePath) {
  if (!filePath) return false;
  try {
    const stat = fs.statSync(filePath);
    if (!stat.isFile()) return false;
    if (process.platform !== "win32") {
      fs.accessSync(filePath, fs.constants.X_OK);
    }
    return true;
  } catch (_) {
    return false;
  }
}

function findInPath(binaryName) {
  const pathEnv = process.env.PATH || "";
  const dirs = pathEnv.split(path.delimiter).filter(Boolean);
  const candidates =
    process.platform === "win32"
      ? [binaryName.endsWith(".exe") ? binaryName : `${binaryName}.exe`, binaryName]
      : [binaryName];

  for (const dir of dirs) {
    for (const name of candidates) {
      const full = path.join(dir, name);
      if (isExecutableFile(full)) {
        return full;
      }
    }
  }
  return null;
}

function getManagedBinaryPath(storageDir) {
  if (!storageDir) return null;
  const asset = getReleaseAssetName();
  if (!asset) return null;
  return path.join(storageDir, "bin", asset);
}

/**
 * Resolve the engo CLI executable in priority order:
 * 1. Explicit user setting (`engo.executablePath`)
 * 2. System PATH (`engo` / `engo.exe`)
 * 3. Extension-managed binary in globalStorageUri
 */
function resolveBinary(configuredPath, storageDir) {
  if (configuredPath && configuredPath.trim()) {
    const expanded = configuredPath.trim();
    if (isExecutableFile(expanded)) {
      return { path: expanded, source: "setting" };
    }
    const onPath = findInPath(expanded);
    if (onPath) {
      return { path: onPath, source: "setting" };
    }
  }

  const pathBin = findInPath("engo");
  if (pathBin) {
    return { path: pathBin, source: "path" };
  }

  const managed = getManagedBinaryPath(storageDir);
  if (managed && isExecutableFile(managed)) {
    return { path: managed, source: "managed" };
  }

  return null;
}

function getBinaryVersion(executablePath) {
  return new Promise((resolve) => {
    cp.execFile(
      executablePath,
      ["version"],
      { timeout: 3000, windowsHide: true },
      (err, stdout) => {
        if (err) {
          resolve(null);
          return;
        }
        const trimmed = String(stdout || "").trim();
        resolve(trimmed || null);
      }
    );
  });
}

function httpGetBuffer(url, maxRedirects = 5) {
  return new Promise((resolve, reject) => {
    const req = https.get(
      url,
      {
        headers: {
          "User-Agent": USER_AGENT,
          Accept: "application/vnd.github+json, application/octet-stream, */*",
        },
      },
      (res) => {
        if (
          res.statusCode >= 300 &&
          res.statusCode < 400 &&
          res.headers.location
        ) {
          res.resume();
          if (maxRedirects <= 0) {
            reject(new Error(`Too many redirects while downloading ${url}`));
            return;
          }
          const nextUrl = new URL(res.headers.location, url).toString();
          httpGetBuffer(nextUrl, maxRedirects - 1).then(resolve, reject);
          return;
        }
        if (res.statusCode !== 200) {
          res.resume();
          reject(new Error(`HTTP ${res.statusCode} fetching ${url}`));
          return;
        }
        const chunks = [];
        res.on("data", (chunk) => chunks.push(chunk));
        res.on("end", () => resolve(Buffer.concat(chunks)));
        res.on("error", reject);
      }
    );
    req.on("error", reject);
    req.setTimeout(30000, () => {
      req.destroy(new Error(`Timed out fetching ${url}`));
    });
  });
}

function parseChecksumForAsset(checksumsText, assetName) {
  const lines = String(checksumsText || "").split(/\r?\n/);
  for (const line of lines) {
    const m = line.trim().match(/^([a-fA-F0-9]{64})\s+\*?(.+)$/);
    if (m && path.basename(m[2].trim()) === assetName) {
      return m[1].toLowerCase();
    }
  }
  return null;
}

function verifySha256(buffer, expectedHex) {
  const actual = crypto.createHash("sha256").update(buffer).digest("hex");
  return actual.toLowerCase() === expectedHex.toLowerCase();
}

/**
 * Download the latest platform-specific engo binary from GitHub Releases,
 * verify its SHA-256 against checksums.txt, and install it in storageDir/bin.
 */
async function downloadLatestBinary(storageDir, reportProgress) {
  const report = typeof reportProgress === "function" ? reportProgress : () => {};
  const assetName = getReleaseAssetName();
  if (!assetName) {
    throw new Error(
      `No prebuilt Engo release binary is available for ${process.platform}/${process.arch}. Build from source with: go build -o engo ./cmd/engo`
    );
  }

  report("Checking latest Engo GitHub Release...");
  const releaseRaw = await httpGetBuffer(LATEST_RELEASE_API);
  const release = JSON.parse(releaseRaw.toString("utf8"));
  const assets = Array.isArray(release.assets) ? release.assets : [];

  const binAsset = assets.find((a) => a && a.name === assetName);
  if (!binAsset || !binAsset.browser_download_url) {
    throw new Error(
      `Release ${release.tag_name || "latest"} does not include asset ${assetName}`
    );
  }

  const checksumAsset = assets.find((a) => a && a.name === "checksums.txt");

  report(`Downloading ${assetName} (${release.tag_name || "latest"})...`);
  const binaryBuf = await httpGetBuffer(binAsset.browser_download_url);

  if (checksumAsset && checksumAsset.browser_download_url) {
    report("Verifying SHA-256 checksum...");
    const checksumBuf = await httpGetBuffer(checksumAsset.browser_download_url);
    const expected = parseChecksumForAsset(
      checksumBuf.toString("utf8"),
      assetName
    );
    if (!expected) {
      throw new Error(`Checksum entry for ${assetName} not found in checksums.txt`);
    }
    if (!verifySha256(binaryBuf, expected)) {
      throw new Error(`SHA-256 checksum mismatch for ${assetName}`);
    }
  }

  const binDir = path.join(storageDir, "bin");
  fs.mkdirSync(binDir, { recursive: true });
  const targetPath = path.join(binDir, assetName);
  const tmpPath = `${targetPath}.tmp-${process.pid}`;
  fs.writeFileSync(tmpPath, binaryBuf, { mode: 0o755 });
  if (process.platform !== "win32") {
    fs.chmodSync(tmpPath, 0o755);
  }
  fs.renameSync(tmpPath, targetPath);

  return {
    path: targetPath,
    tag: release.tag_name || "latest",
    asset: assetName,
  };
}

module.exports = {
  getReleaseAssetName,
  getManagedBinaryPath,
  resolveBinary,
  getBinaryVersion,
  parseChecksumForAsset,
  verifySha256,
  downloadLatestBinary,
};
