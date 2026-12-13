"""Entry point for the `again` console script.

The wheel carries the again binary for one platform. This replaces the Python
process with that binary, so signals, exit codes and the terminal behave as if
the binary had been run directly.
"""

import os
import sys
from pathlib import Path


def binary_path() -> Path:
    return Path(__file__).resolve().parent / "bin" / "again"


def main() -> int:
    if sys.platform == "win32":
        print("again: Windows is not supported yet. See https://github.com/msaeedsaeedi/again/issues/15", file=sys.stderr)
        return 1

    path = binary_path()
    if not path.is_file():
        print(f"again: no binary for this platform in {path.parent}", file=sys.stderr)
        return 1

    try:
        os.execv(str(path), [str(path), *sys.argv[1:]])
    except OSError as err:
        print(f"again: could not start {path}: {err}", file=sys.stderr)
        return 1
    return 0  # Not reached: execv replaces the process.


if __name__ == "__main__":
    sys.exit(main())
