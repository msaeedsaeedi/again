package infra

import (
	"bytes"
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/msaeedsaeedi/again/internal/domain"
)

func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}
}

func runOnce(t *testing.T, cfg *domain.RunConfig) (domain.RunResult, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	res := NewCommandRunner().Run(context.Background(), cfg, 1, &out, nil)
	return res, &out
}

func TestRunUsesWorkDir(t *testing.T) {
	skipOnWindows(t)
	dir, err := filepath.EvalSymlinks(t.TempDir()) // macOS temp dirs are symlinks.
	if err != nil {
		t.Fatal(err)
	}
	res, _ := runOnce(t, &domain.RunConfig{Command: []string{"pwd -P"}, WorkDir: dir})
	if !res.Success {
		t.Fatalf("run failed: %v", res.Error)
	}
	if got := strings.TrimSpace(string(res.Stdout)); got != dir {
		t.Errorf("pwd = %q, want %q", got, dir)
	}
}

func TestRunSetsNestedMarker(t *testing.T) {
	skipOnWindows(t)
	res, _ := runOnce(t, &domain.RunConfig{Command: []string{"echo $AGAIN_NESTED"}})
	if got := strings.TrimSpace(string(res.Stdout)); got != "1" {
		t.Errorf("AGAIN_NESTED = %q, want 1", got)
	}
}

func TestRunDoesNotWaitForBackgroundChildHoldingOutput(t *testing.T) {
	skipOnWindows(t)
	start := time.Now()
	res, _ := runOnce(t, &domain.RunConfig{Command: []string{"sleep 10 & echo started"}})
	elapsed := time.Since(start)

	if !res.Success {
		t.Fatalf("run failed: %v", res.Error)
	}
	if elapsed > 5*time.Second {
		t.Errorf("run took %v; it waited for the background child", elapsed)
	}
	if got := strings.TrimSpace(string(res.Stdout)); got != "started" {
		t.Errorf("stdout = %q, want started", got)
	}
}

func TestRunReportsExitCodeWithBackgroundChild(t *testing.T) {
	skipOnWindows(t)
	res, _ := runOnce(t, &domain.RunConfig{Command: []string{"sleep 10 & exit 4"}})
	if res.Success || res.ExitCode != 4 {
		t.Errorf("Success=%v ExitCode=%d, want failure with exit code 4", res.Success, res.ExitCode)
	}
}

func TestRunTimeout(t *testing.T) {
	skipOnWindows(t)
	res, _ := runOnce(t, &domain.RunConfig{Command: []string{"sleep 10"}, Timeout: 100 * time.Millisecond})
	if res.Success {
		t.Fatal("timed-out run reported success")
	}
	if res.Error == nil || !strings.Contains(res.Error.Error(), "timeout") {
		t.Errorf("error = %v, want a timeout error", res.Error)
	}
}
