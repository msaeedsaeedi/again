#!/usr/bin/env node
// Builds the npm packages for a release.
//
//   node packaging/npm/build.mjs --version 1.0.0 --dist dist --out out/npm
//
// --dist holds the binaries from the release build, named
// again-v<version>-<os>-<arch>. The output is one tarball per package, ready
// for "npm publish <tarball>". Binaries are never checked into the repo.
import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, readFileSync, writeFileSync, chmodSync, existsSync, rmSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(here, "..", "..");

const args = Object.fromEntries(
  process.argv.slice(2).reduce((pairs, arg, i, all) => {
    if (arg.startsWith("--")) pairs.push([arg.slice(2), all[i + 1]]);
    return pairs;
  }, []),
);
const version = args.version;
const dist = resolve(args.dist ?? join(repoRoot, "dist"));
const out = resolve(args.out ?? join(repoRoot, "out", "npm"));
if (!version || !/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(version)) {
  throw new Error(`--version must be a semantic version, got ${version}`);
}

// Platform packages: npm process.platform / process.arch names.
const platforms = [
  { os: "linux", cpu: "x64", goos: "linux", goarch: "amd64" },
  { os: "linux", cpu: "arm64", goos: "linux", goarch: "arm64" },
  { os: "darwin", cpu: "x64", goos: "darwin", goarch: "amd64" },
  { os: "darwin", cpu: "arm64", goos: "darwin", goarch: "arm64" },
];

const license = readFileSync(join(repoRoot, "LICENSE"), "utf8");
const readme = readFileSync(join(repoRoot, "README.md"), "utf8");
const pkgName = (p) => `again-cli-${p.os}-${p.cpu}`;

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });

const tarballs = [];

function pack(dir) {
  const name = execFileSync("npm", ["pack", "--pack-destination", out, "--silent"], { cwd: dir })
    .toString()
    .trim()
    .split("\n")
    .pop();
  tarballs.push(join(out, name));
}

// One package per platform. It holds only the binary and a package.json that
// npm uses to skip it on other machines.
for (const p of platforms) {
  const binary = join(dist, `again-v${version}-${p.goos}-${p.goarch}`);
  if (!existsSync(binary)) throw new Error(`missing binary ${binary}`);

  const dir = join(out, "src", pkgName(p));
  mkdirSync(join(dir, "bin"), { recursive: true });
  copyFileSync(binary, join(dir, "bin", "again"));
  chmodSync(join(dir, "bin", "again"), 0o755);
  writeFileSync(join(dir, "LICENSE"), license);
  writeFileSync(
    join(dir, "README.md"),
    `# ${pkgName(p)}\n\nThe \`again\` binary for ${p.os} ${p.cpu}. Install \`again-cli\` instead.\n`,
  );
  writeFileSync(
    join(dir, "package.json"),
    JSON.stringify(
      {
        name: pkgName(p),
        version,
        description: `The again binary for ${p.os} ${p.cpu}. Use the again-cli package.`,
        license: "MIT",
        repository: { type: "git", url: "git+https://github.com/msaeedsaeedi/again.git" },
        os: [p.os],
        cpu: [p.cpu],
        files: ["bin/", "README.md", "LICENSE"],
      },
      null,
      2,
    ) + "\n",
  );
  pack(dir);
}

// The main package. It is the one users install, and depends on the
// platform packages above with the same exact version.
const mainDir = join(out, "src", "again-cli");
mkdirSync(join(mainDir, "bin"), { recursive: true });
copyFileSync(join(here, "again-cli", "bin", "again.js"), join(mainDir, "bin", "again.js"));
chmodSync(join(mainDir, "bin", "again.js"), 0o755);
writeFileSync(join(mainDir, "LICENSE"), license);
writeFileSync(join(mainDir, "README.md"), readme);
const mainPkg = JSON.parse(readFileSync(join(here, "again-cli", "package.json"), "utf8"));
mainPkg.version = version;
mainPkg.optionalDependencies = Object.fromEntries(platforms.map((p) => [pkgName(p), version]));
writeFileSync(join(mainDir, "package.json"), JSON.stringify(mainPkg, null, 2) + "\n");
pack(mainDir);

console.log(tarballs.join("\n"));
