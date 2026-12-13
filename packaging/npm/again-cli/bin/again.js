#!/usr/bin/env node
// Starts the again binary that matches this machine. The binary ships in a
// platform package (again-cli-<os>-<cpu>) listed in optionalDependencies, so
// npm installs only the one for this machine and no network access is needed.
"use strict";

const { spawnSync } = require("node:child_process");
const fs = require("node:fs");

const PLATFORM_PACKAGES = {
  "linux-x64": "again-cli-linux-x64",
  "linux-arm64": "again-cli-linux-arm64",
  "darwin-x64": "again-cli-darwin-x64",
  "darwin-arm64": "again-cli-darwin-arm64",
};

const key = `${process.platform}-${process.arch}`;
const pkg = PLATFORM_PACKAGES[key];
if (!pkg) {
  console.error(`again: no prebuilt binary for ${key}.`);
  console.error("Build from source instead: https://github.com/msaeedsaeedi/again#from-source");
  process.exit(1);
}

let binPath;
try {
  binPath = require.resolve(`${pkg}/bin/again`);
} catch {
  console.error(`again: the ${pkg} package is missing.`);
  console.error("Reinstall it with: npm install -g again-cli");
  process.exit(1);
}

// npm keeps the executable bit from the tarball, but restore it if a
// package manager dropped it, so the command still starts.
try {
  fs.accessSync(binPath, fs.constants.X_OK);
} catch {
  fs.chmodSync(binPath, 0o755);
}

const result = spawnSync(binPath, process.argv.slice(2), { stdio: "inherit" });
if (result.error) {
  console.error(`again: could not start ${binPath}: ${result.error.message}`);
  process.exit(1);
}
if (result.signal) {
  // Exit the way the child did, so a shell sees the same signal status.
  process.kill(process.pid, result.signal);
}
process.exit(result.status ?? 1);
