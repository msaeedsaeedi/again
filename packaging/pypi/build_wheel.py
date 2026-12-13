#!/usr/bin/env python3
"""Build the again-cli wheels for a release, using only the standard library.

    python3 packaging/pypi/build_wheel.py --version 1.0.0 --dist dist --out out/pypi

--dist holds the release binaries, named again-v<version>-<os>-<arch>. Each
wheel is platform specific and contains one binary, so pip installs only the
right one. Wheels are written to --out.
"""

import argparse
import base64
import hashlib
import io
import re
import stat
import sys
import zipfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parent.parent

# Go target -> wheel platform tag. The binaries are static (CGO_ENABLED=0),
# so manylinux2014 is a safe baseline.
PLATFORMS = [
    ("linux", "amd64", "manylinux2014_x86_64"),
    ("linux", "arm64", "manylinux2014_aarch64"),
    ("darwin", "amd64", "macosx_11_0_x86_64"),
    ("darwin", "arm64", "macosx_11_0_arm64"),
]

DIST_NAME = "again_cli"
PROJECT_NAME = "again-cli"


def record_hash(data: bytes) -> str:
    digest = hashlib.sha256(data).digest()
    return "sha256=" + base64.urlsafe_b64encode(digest).rstrip(b"=").decode()


def build(version: str, dist: Path, out: Path) -> list[Path]:
    package_dir = HERE / DIST_NAME
    readme = (HERE / "README.md").read_text(encoding="utf-8")
    license_text = (REPO / "LICENSE").read_text(encoding="utf-8")
    pyproject = (HERE / "pyproject.toml").read_text(encoding="utf-8")
    requires_python = re.search(r'requires-python = "([^"]+)"', pyproject).group(1)

    out.mkdir(parents=True, exist_ok=True)
    wheels = []

    for goos, goarch, plat in PLATFORMS:
        binary = dist / f"again-v{version}-{goos}-{goarch}"
        if not binary.is_file():
            raise SystemExit(f"missing binary: {binary}")

        wheel_name = f"{DIST_NAME}-{version}-py3-none-{plat}.whl"
        wheel_path = out / wheel_name
        dist_info = f"{DIST_NAME}-{version}.dist-info"

        # Files in the package, as (archive path, bytes, mode).
        files = []
        for py in sorted(package_dir.glob("*.py")):
            files.append((f"{DIST_NAME}/{py.name}", py.read_bytes(), 0o644))
        files.append((f"{DIST_NAME}/bin/again", binary.read_bytes(), 0o755))

        metadata = "\n".join([
            "Metadata-Version: 2.1",
            f"Name: {PROJECT_NAME}",
            f"Version: {version}",
            "Summary: Run a command many times with a live TUI, JSON, JSONL, or raw output",
            "License: MIT",
            f"Requires-Python: {requires_python}",
            "Project-URL: Homepage, https://github.com/msaeedsaeedi/again",
            "Project-URL: Issues, https://github.com/msaeedsaeedi/again/issues",
            "Classifier: Programming Language :: Python :: 3",
            "Classifier: Operating System :: POSIX",
            "Description-Content-Type: text/markdown",
            "",
            readme,
        ]).encode()
        wheel_meta = (
            "Wheel-Version: 1.0\n"
            "Generator: again build_wheel.py\n"
            "Root-Is-Purelib: false\n"
            f"Tag: py3-none-{plat}\n"
        ).encode()
        entry_points = b"[console_scripts]\nagain = again_cli.__main__:main\n"

        files += [
            (f"{dist_info}/METADATA", metadata, 0o644),
            (f"{dist_info}/WHEEL", wheel_meta, 0o644),
            (f"{dist_info}/entry_points.txt", entry_points, 0o644),
            (f"{dist_info}/LICENSE", license_text.encode(), 0o644),
        ]

        record_lines = [f"{name},{record_hash(data)},{len(data)}" for name, data, _ in files]
        record_lines.append(f"{dist_info}/RECORD,,")
        files.append((f"{dist_info}/RECORD", ("\n".join(record_lines) + "\n").encode(), 0o644))

        if wheel_path.exists():
            wheel_path.unlink()
        with zipfile.ZipFile(wheel_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
            for name, data, mode in files:
                info = zipfile.ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
                info.external_attr = (stat.S_IFREG | mode) << 16
                info.compress_type = zipfile.ZIP_DEFLATED
                zf.writestr(info, data)
        wheels.append(wheel_path)

    return wheels


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--version", required=True)
    parser.add_argument("--dist", type=Path, default=REPO / "dist")
    parser.add_argument("--out", type=Path, default=REPO / "out" / "pypi")
    args = parser.parse_args()

    if not re.fullmatch(r"\d+\.\d+\.\d+", args.version):
        print("--version must look like 1.0.0 (PyPI needs PEP 440 versions)", file=sys.stderr)
        return 2

    for wheel in build(args.version, args.dist.resolve(), args.out.resolve()):
        print(wheel)
    return 0


if __name__ == "__main__":
    sys.exit(main())
