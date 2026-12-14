#!/usr/bin/env node
"use strict";

const crypto = require("node:crypto");
const fs = require("node:fs");
const http = require("node:http");
const https = require("node:https");
const os = require("node:os");
const path = require("node:path");

const pkg = require("../package.json");

const REPO = "chasoft/xlocal";
const MAX_REDIRECTS = 10;
const REQUEST_TIMEOUT_MS = 30_000;

const PLATFORM_MAP = {
  darwin: "darwin",
  linux: "linux",
};

const ARCH_MAP = {
  x64: "amd64",
  arm64: "arm64",
};

function resolvePlatform(platform = process.platform, arch = process.arch) {
  const goos = PLATFORM_MAP[platform];
  const goarch = ARCH_MAP[arch];

  if (!goos || !goarch) {
    const supported = Object.keys(PLATFORM_MAP)
      .flatMap((p) => Object.keys(ARCH_MAP).map((a) => `${p}/${a}`))
      .join(", ");
    throw new Error(
      `Unsupported platform ${platform}/${arch}. Supported platforms: ${supported}. ` +
        `You can still build from source with Go 1.24+: https://github.com/${REPO}#install--build`
    );
  }

  return { goos, goarch };
}

function getAssetName(platform = process.platform, arch = process.arch) {
  const { goos, goarch } = resolvePlatform(platform, arch);
  return `xlocal-${goos}-${goarch}`;
}

function getVendorDir() {
  return path.join(__dirname, "..", "vendor");
}

function getBinaryPath() {
  return path.join(getVendorDir(), "xlocal");
}

function getDownloadBaseUrl(version = pkg.version) {
  const override = process.env.XLOCAL_DOWNLOAD_BASE_URL;
  if (override && override.trim() !== "") {
    return override.trim().replace(/\/+$/, "");
  }
  const tag = version.startsWith("v") ? version : `v${version}`;
  return `https://github.com/${REPO}/releases/download/${tag}`;
}

function isTruthyEnv(name) {
  const val = (process.env[name] || "").trim().toLowerCase();
  return val === "1" || val === "true" || val === "yes";
}

function fetchBuffer(urlString, redirectsLeft = MAX_REDIRECTS) {
  return new Promise((resolve, reject) => {
    const parsed = new URL(urlString);
    const client = parsed.protocol === "http:" ? http : https;

    const req = client.get(
      parsed,
      {
        headers: {
          "User-Agent": `xlocal-cli/${pkg.version}`,
          Accept: "application/octet-stream, text/plain, */*",
        },
        timeout: REQUEST_TIMEOUT_MS,
      },
      (res) => {
        const status = res.statusCode || 0;

        if (status >= 300 && status < 400 && res.headers.location) {
          res.resume();
          if (redirectsLeft <= 0) {
            reject(new Error(`Too many redirects while downloading ${urlString}`));
            return;
          }
          const nextUrl = new URL(res.headers.location, parsed).toString();
          resolve(fetchBuffer(nextUrl, redirectsLeft - 1));
          return;
        }

        if (status !== 200) {
          const chunks = [];
          res.on("data", (c) => chunks.push(c));
          res.on("end", () => {
            const snippet = Buffer.concat(chunks).toString("utf8").slice(0, 200).trim();
            reject(
              new Error(
                `Failed to download ${urlString} (HTTP ${status})${snippet ? `: ${snippet}` : ""}`
              )
            );
          });
          return;
        }

        const chunks = [];
        res.on("data", (chunk) => chunks.push(chunk));
        res.on("end", () => resolve(Buffer.concat(chunks)));
        res.on("error", reject);
      }
    );

    req.on("timeout", () => {
      req.destroy(new Error(`Request timed out after ${REQUEST_TIMEOUT_MS}ms: ${urlString}`));
    });
    req.on("error", reject);
  });
}

function parseChecksumForAsset(checksumsText, assetName) {
  for (const rawLine of checksumsText.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) continue;
    const match = line.match(/^([a-fA-F0-9]{64})\s+\*?(.+)$/);
    if (!match) continue;
    const hash = match[1].toLowerCase();
    const file = path.basename(match[2].trim());
    if (file === assetName) {
      return hash;
    }
  }
  return null;
}

function sha256(buffer) {
  return crypto.createHash("sha256").update(buffer).digest("hex");
}

async function downloadBinary({ silent = false } = {}) {
  if (isTruthyEnv("XLOCAL_SKIP_DOWNLOAD")) {
    if (!silent) {
      console.log("[xlocal-cli] Skipping binary download (XLOCAL_SKIP_DOWNLOAD is set).");
    }
    return null;
  }

  const assetName = getAssetName();
  const baseUrl = getDownloadBaseUrl();
  const binaryUrl = `${baseUrl}/${assetName}`;
  const checksumsUrl = `${baseUrl}/checksums.txt`;
  const vendorDir = getVendorDir();
  const destPath = getBinaryPath();

  if (!silent) {
    console.log(`[xlocal-cli] Downloading ${assetName} (v${pkg.version})...`);
  }

  const binaryBuffer = await fetchBuffer(binaryUrl);

  if (!isTruthyEnv("XLOCAL_SKIP_CHECKSUM")) {
    let checksumsBuffer;
    try {
      checksumsBuffer = await fetchBuffer(checksumsUrl);
    } catch (err) {
      throw new Error(
        `Could not download checksums.txt to verify ${assetName}: ${err.message}. ` +
          `Set XLOCAL_SKIP_CHECKSUM=1 only if you are using a custom mirror without checksums.`
      );
    }

    const expectedHash = parseChecksumForAsset(checksumsBuffer.toString("utf8"), assetName);
    if (!expectedHash) {
      throw new Error(`No SHA-256 checksum entry found for ${assetName} in ${checksumsUrl}`);
    }

    const actualHash = sha256(binaryBuffer);
    if (actualHash !== expectedHash) {
      throw new Error(
        `Checksum mismatch for ${assetName}: expected ${expectedHash}, got ${actualHash}`
      );
    }
  }

  fs.mkdirSync(vendorDir, { recursive: true });
  const tmpPath = path.join(
    vendorDir,
    `.xlocal.tmp-${process.pid}-${crypto.randomBytes(4).toString("hex")}`
  );

  try {
    fs.writeFileSync(tmpPath, binaryBuffer, { mode: 0o755 });
    fs.chmodSync(tmpPath, 0o755);
    fs.renameSync(tmpPath, destPath);
  } catch (err) {
    try {
      if (fs.existsSync(tmpPath)) fs.unlinkSync(tmpPath);
    } catch {
      // ignore cleanup failure
    }
    throw err;
  }

  if (!silent) {
    console.log(`[xlocal-cli] Installed xlocal binary to ${destPath}`);
    if (os.platform() === "linux") {
      console.log(
        "[xlocal-cli] Tip: On Linux, run `xlocal` to grant port 80/443 capability (cap_net_bind_service) via the guided setup."
      );
    }
  }

  return destPath;
}

if (require.main === module) {
  downloadBinary().catch((err) => {
    console.error(`[xlocal-cli] Installation failed: ${err.message}`);
    process.exit(1);
  });
}

module.exports = {
  downloadBinary,
  getAssetName,
  getBinaryPath,
  getDownloadBaseUrl,
  parseChecksumForAsset,
  resolvePlatform,
};
