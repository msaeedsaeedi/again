//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/msaeedsaeedi/again/internal/infra"
)

// againProcess runs this test binary as the again CLI with args and returns
// its exit code, stdout and stderr. Child commands inherit the environment, so
// a nested again call reaches main() too.
func againProcess(t *testing.T, env []string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(append(os.Environ(), runMainEnv+"=1"), env...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
	err := cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("run: %v", err)
		}
		code = ee.ExitCode()
	}
	return code, outBuf.String(), errBuf.String()
}

func TestCommandKeepsItsOwnDoubleDash(t *testing.T) {
	// The command is "echo a -- b". Its "--" must not be consumed.
	code, stdout, stderr := againProcess(t, nil, "-f", "raw", "-v", "silent", "--", "echo", "a", "--", "b")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stdout != "a -- b\n" {
		t.Errorf("stdout = %q, want %q", stdout, "a -- b\n")
	}
}

func TestNestedAgainKeepsInnerArguments(t *testing.T) {
	self := os.Args[0]
	code, stdout, stderr := againProcess(t, nil,
		"-f", "json", "--",
		self, "-n", "2", "-f", "jsonl", "--", "echo", "inner",
	)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	var outer struct {
		Results []struct {
			Stdout string `json:"stdout"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(stdout), &outer); err != nil {
		t.Fatalf("outer output is not JSON: %v\n%s", err, stdout)
	}
	if len(outer.Results) != 1 {
		t.Fatalf("outer has %d results, want 1", len(outer.Results))
	}
	inner := strings.Split(strings.TrimSuffix(outer.Results[0].Stdout, "\n"), "\n")
	// Two run records and a summary: the inner -n 2 and -f jsonl were honoured.
	if len(inner) != 3 {
		t.Fatalf("inner produced %d lines, want 3: %q", len(inner), outer.Results[0].Stdout)
	}
	if !strings.Contains(inner[2], `"type":"summary"`) {
		t.Errorf("last inner line is not the summary: %q", inner[2])
	}
}

func TestNestedAgainDefaultsToRaw(t *testing.T) {
	// Inside another again, the default format must not draw a second TUI.
	code, stdout, stderr := againProcess(t, []string{infra.NestedEnvName + "=1"}, "-v", "silent", "--", "echo", "hi")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stdout != "hi\n" {
		t.Errorf("stdout = %q, want raw output %q", stdout, "hi\n")
	}
}

func TestNestedAgainRefusesExplicitTUI(t *testing.T) {
	code, _, stderr := againProcess(t, []string{infra.NestedEnvName + "=1"}, "-f", "tui", "--", "echo", "hi")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr, "cannot run inside another again") {
		t.Errorf("stderr = %q", stderr)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("runtime refusal printed the usage text: %q", stderr)
	}
}

func TestNonTerminalDefaultsToRaw(t *testing.T) {
	// The test binary's stdout is a pipe, so the default format is raw.
	code, stdout, _ := againProcess(t, nil, "-v", "silent", "--", "echo", "piped")
	if code != 0 || stdout != "piped\n" {
		t.Errorf("exit %d stdout %q, want raw output", code, stdout)
	}
}

func TestExplicitTUIWithoutTerminalIsAnError(t *testing.T) {
	code, _, stderr := againProcess(t, nil, "-f", "tui", "--", "echo", "hi")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr, "needs a terminal") {
		t.Errorf("stderr = %q", stderr)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("runtime error printed the usage text: %q", stderr)
	}
}

func TestArgumentErrorsPrintUsage(t *testing.T) {
	code, _, stderr := againProcess(t, nil, "-n", "0", "--", "echo")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr, "Usage:") {
		t.Errorf("argument error did not print usage: %q", stderr)
	}
}

func TestStopOnErrorExitCode(t *testing.T) {
	code, _, stderr := againProcess(t, nil, "-v", "silent", "-n", "3", "-s", "--", "false")
	if code != exitStoppedEarly {
		t.Errorf("exit %d, want %d (stderr %q)", code, exitStoppedEarly, stderr)
	}
}

func TestTimeoutFlagFailsSlowRun(t *testing.T) {
	code, stdout, _ := againProcess(t, nil, "-f", "json", "--timeout", "100ms", "--", "sleep", "5")
	if code != 0 {
		t.Errorf("exit %d, want 0: the batch ran to the end", code)
	}
	if !strings.Contains(stdout, "timeout: command exceeded 100ms") {
		t.Errorf("stdout does not report the timeout: %q", stdout)
	}
}

func TestWorkdirFlag(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := againProcess(t, nil, "-v", "silent", "-C", dir, "--", "pwd", "-P")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Errorf("pwd printed nothing")
	}
}

func TestWorkdirMissingIsRuntimeError(t *testing.T) {
	code, _, stderr := againProcess(t, nil, "-C", "/does/not/exist", "--", "echo")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("runtime error printed usage: %q", stderr)
	}
}

func TestVerbositySilentPrintsNoStatus(t *testing.T) {
	_, stdout, stderr := againProcess(t, nil, "-v", "silent", "-n", "2", "-f", "raw", "--", "echo", "x")
	if stdout != "x\nx\n" {
		t.Errorf("stdout = %q", stdout)
	}
	if stderr != "" {
		t.Errorf("silent wrote to stderr: %q", stderr)
	}
}

func TestResolveFormatDefaults(t *testing.T) {
	t.Setenv(infra.NestedEnvName, "")
	opts := &options{format: "tui"}
	got, err := resolveFormat(opts)
	if err != nil {
		t.Fatalf("resolveFormat: %v", err)
	}
	if got != string(domain.FormatRaw) {
		t.Errorf("default format without a terminal = %q, want raw", got)
	}

	opts = &options{format: "json", formatSet: true}
	if got, _ := resolveFormat(opts); got != "json" {
		t.Errorf("explicit json = %q", got)
	}
}
