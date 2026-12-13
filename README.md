# again - <sub><sup>`v1.0.1`</sup></sub>

[![CI](https://github.com/msaeedsaeedi/again/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/msaeedsaeedi/again/actions/workflows/ci.yml)
[![GitHub release](https://img.shields.io/github/v/release/msaeedsaeedi/again)](https://github.com/msaeedsaeedi/again/releases)
[![npm](https://img.shields.io/npm/v/again-cli)](https://www.npmjs.com/package/again-cli)
[![PyPI](https://img.shields.io/pypi/v/again-cli)](https://pypi.org/project/again-cli/)
[![License: MIT](https://img.shields.io/github/license/msaeedsaeedi/again)](LICENSE)

**again** is a high-performance CLI utility designed to execute commands repeatedly while providing a rich, interactive Terminal User Interface (TUI). Perfect for debugging flaky tests, benchmarking scripts, or stress-testing local services.

---

![Again TUI Screenshot](docs/image.png)

## ✨ Features

* **Interactive TUI:** Real-time dashboard powered by [Bubble Tea](https://github.com/charmbracelet/bubbletea) with live output streaming and history navigation.
* **Flexible Outputs:** Support for `TUI`, `JSON` (for automation), `JSONL` (streaming, one record per line), and `Raw` (standard stdout) formats.
* **Built for Reliability:** Sequential by default, or parallel with `-j`, with output size protection to prevent resource exhaustion.
* **Intuitive Controls:** Navigation via arrows/page keys, `a` for a detailed analytics popup (press `a` or `esc` to close), and graceful cancellation with `Ctrl+C`.
* **Cross-Platform:** Native support for Linux and macOS. Windows is not supported yet.

## 🚀 Installation

Pick the option that suits you. Each one installs the same `again` command.

| Method | Command |
| --- | --- |
| **npm** (Linux, macOS) | `npm install -g again-cli` or `npx again-cli -- echo hi` |
| **pip** (Linux, macOS) | `pip install again-cli` |
| **Go** | `go install github.com/msaeedsaeedi/again/cmd/again@latest` |
| **Install script** (Linux, macOS) | `curl -fsSL https://raw.githubusercontent.com/msaeedsaeedi/again/master/scripts/install.sh \| sh` |
| **Release binary** | Download from [GitHub Releases](https://github.com/msaeedsaeedi/again/releases) and check `SHA256SUMS` |

The install script accepts `AGAIN_VERSION=1.0.0` to pick a release and `AGAIN_PREFIX` to choose the install directory.

Windows is not supported yet. Track it in [#15](https://github.com/msaeedsaeedi/again/issues/15).

### From Source

```bash
# Clone and build manually
go build -o bin/again cmd/again/main.go

# Or using the Taskfile
task build
```

## 🛠 Usage

```bash
again [flags] -- <command>
```

### Quick Examples

| Use Case | Command |
| --- | --- |
| **Standard TUI** | `again -n 10 -- echo "Hello World"` |
| **Flaky Test Check** | `again -n 50 --format json -- go test ./...` |
| **Benchmark** | `again -n 100 -f json -- ./script.sh` |
| **Streaming JSON** | `again -n 100 -f jsonl -- ./script.sh \| jq .exit_code` |
| **Raw Stream** | `again -n 5 --format raw -- date` |
| **Parallel with early stop** | `again -n 100 -j 4 -s -- ./flaky-test.sh` |
| **Timeout per run** | `again -n 5 --timeout 2s -- ./check.sh` |
| **Run in a directory** | `again -n 3 -C ./service -- ./check.sh` |

### Configuration Flags

* `-n, --times` : Number of iterations (Default: `1`).
* `-f, --format` : Output mode: `tui`, `json`, `jsonl`, or `raw`. Defaults to `tui` on a terminal and `raw` otherwise (piped output, or a nested `again`).
* `-v, --verbosity` : `silent` prints no status lines or summary. `normal` (default) prints run status and a summary. `verbose` also prints each command line before it runs. Affects `tui` and `raw` only; `json` and `jsonl` always carry the full data.
* `-j, --jobs` : Number of runs to execute in parallel (Default: `1`).
* `-s, --stop-on-error` : Stop the batch after the first failed run. Runs already in progress finish.
* `--timeout` : Stop a run that takes longer than this, such as `500ms` or `2s`. `0` means no limit (Default).
* `-C, --workdir` : Directory to run the command in.
* `-h, --help` : Show help information.
* `--version` : Show the version.

Put the command after `--`. Everything after the first `--` is the command, so its own flags and any `--` it uses are kept. Nested calls work the same way:

```bash
again -n 2 -- git log --oneline -- path
again -n 1 -f json -- again -n 3 -f jsonl -- echo inner
```

Inside another `again`, the default format is `raw`. Asking for `-f tui` there is an error, because two TUIs would fight over the terminal.

### Exit Status

| Code | Meaning |
| --- | --- |
| `0` | The batch ran to the end. This does not depend on whether the commands succeeded. |
| `1` | Invalid arguments or an internal error. |
| `3` | Stopped early by `--stop-on-error` after a failed run. |
| `130` | Interrupted by `SIGINT` (Ctrl+C), or the TUI was quit before the last run finished. |
| `143` | Interrupted by `SIGTERM`. |

An interrupted batch never exits `0`, in every output mode. `json` still prints the results collected so far. Quitting the TUI after the last run has finished exits `0`.

Status lines and the summary go to **stderr** in `raw` mode, so stdout carries only the command's output.

---

## 📊 Output Modes

### 1. JSON (Machine Readable)

Ideal for CI/CD pipelines and scripting.

```json
{
  "results": [
    {
      "id": 1,
      "exit_code": 0,
      "success": true,
      "duration_ms": 5.2,
      "stdout": "...",
      "stderr": ""
    }
  ],
  "summary": {
    "runs": 1,
    "succeeded": 1,
    "failed": 0,
    "min_ms": 5.2,
    "max_ms": 5.2,
    "avg_ms": 5.2,
    "p95_ms": 5.2
  }
}

```

A run that is cancelled (Ctrl+C, SIGTERM, or quitting the TUI mid-batch) or that hits `--timeout` is reported as `"success": false` and counted in `failed`. Its `exit_code` is `-1`, and `error` says `cancelled` or `timeout: command exceeded <limit>`.

Results are sorted by `id`, even with `--jobs`. Output that is not valid UTF-8 is shown with invalid bytes replaced, and `stdout_base64` / `stderr_base64` hold the exact bytes when present.

### 2. JSONL (Streaming)

Prints one compact JSON object per line, written as soon as each run completes, so results can be piped into tools like `jq` while `again` is still running. Nothing is buffered until the end.

```json
{"type":"run","id":1,"exit_code":0,"success":true,"duration_ms":5,"stdout":"..."}
{"type":"run","id":2,"exit_code":1,"success":false,"duration_ms":4,"stderr":"...","error":"exit status 1"}
{"type":"summary","runs":2,"succeeded":1,"failed":1,"min_ms":4,"max_ms":5,"avg_ms":4.5,"p95_ms":5}
```

* `type`: Record kind. `"run"` for each completed run, and one final `"summary"` record with the batch statistics. Consumers should check this field and ignore types they don't recognize.
* The remaining fields are the same as each entry of the `json` format's `results` array: `id`, `exit_code`, `success`, `duration_ms`, `stdout`, `stderr`, and `error` (`stdout`, `stderr` and `error` are omitted when empty).
* `stdout` and `stderr` are JSON-escaped, so output containing newlines never spans more than one line.
* Lines are written in **completion order**. With `--jobs 1` this matches `id` order; with more jobs, runs that finish earlier are printed first, so use `id` to correlate records.

### 3. Raw

Direct stdout/stderr pass-through with minimal headers for logging. Status lines and the final summary go to stderr.

---

## 🏗 Architecture

The project follows **Clean Architecture** principles to separate business logic from the CLI and TUI infrastructure:

* `internal/domain`: Core models and logic.
* `internal/app`: Orchestration and execution logic.
* `internal/ui`: Formatter implementations (Bubble Tea, JSON).
* `internal/infra`: Low-level command execution.

---

## 🤝 Contributing

Contributions are welcome. Read the [contribution guidelines](CONTRIBUTING.md) first.

## 🔒 Security

Please report vulnerabilities privately, as described in the [security policy](SECURITY.md).

---

## 📄 License

MIT © msaeedsaeedi. See [LICENSE](LICENSE) for details.
