package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/msaeedsaeedi/again/internal/infra"
	"github.com/msaeedsaeedi/again/internal/ui"
)

// syncBuffer is a bytes.Buffer safe for concurrent use.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// runRecordLines returns the jsonl lines of run records, leaving out the
// final summary record, so tests can check the runs themselves.
func runRecordLines(out string) []string {
	var runs []string
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if strings.Contains(line, `"type":"summary"`) {
			continue
		}
		runs = append(runs, line)
	}
	return runs
}

// recordingHandler wraps a handler and snapshots the output written so far
// whenever a run starts.
type recordingHandler struct {
	ResultHandler
	out            *syncBuffer
	outputAtStarts map[int]string
}

func (h *recordingHandler) OnStart(runID int) {
	h.outputAtStarts[runID] = h.out.String()
	h.ResultHandler.OnStart(runID)
}

func TestJSONLStreamsEachRunAsItCompletes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	const times = 3
	out := &syncBuffer{}
	handler := &recordingHandler{
		ResultHandler:  ui.NewJSONLFormatter(out),
		out:            out,
		outputAtStarts: map[int]string{},
	}
	cfg := &domain.RunConfig{
		Command: []string{"printf 'hello\\nworld\\n'"},
		Times:   times,
		Format:  domain.FormatJSONL,
	}

	if err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(context.Background(), cfg, handler); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	// The first line must already be written before the last run starts.
	before := handler.outputAtStarts[times]
	if n := strings.Count(before, "\n"); n != times-1 {
		t.Fatalf("before run %d started, got %d lines, want %d: %q", times, n, times-1, before)
	}

	lines := runRecordLines(out.String())
	if len(lines) != times {
		t.Fatalf("got %d lines, want %d: %q", len(lines), times, out.String())
	}
	for i, line := range lines {
		var rec struct {
			Type    string `json:"type"`
			ID      int    `json:"id"`
			Success bool   `json:"success"`
			Stdout  string `json:"stdout"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("line %d is not valid JSON: %v: %q", i+1, err, line)
		}
		if rec.Type != "run" || rec.ID != i+1 || !rec.Success || rec.Stdout != "hello\nworld\n" {
			t.Errorf("line %d: unexpected record %+v", i+1, rec)
		}
	}
}

func TestGetFormatterJSONL(t *testing.T) {
	if _, ok := getFormatter(&domain.RunConfig{Format: domain.FormatJSONL}).(*ui.JSONLFormatter); !ok {
		t.Fatal("getFormatter did not return a JSONLFormatter for jsonl")
	}
}

// countingHandler records how the executor drives a ResultHandler.
type countingHandler struct {
	completed int
	finished  int
}

func (h *countingHandler) OnStart(int)                                 {}
func (h *countingHandler) OnComplete(domain.RunResult)                 { h.completed++ }
func (h *countingHandler) OnFinish()                                   { h.finished++ }
func (h *countingHandler) GetOutputWriters(int) (io.Writer, io.Writer) { return nil, nil }

// slowFromRun returns a shell command that finishes immediately until run
// number n, then signals that it started and sleeps. The returned path exists
// once the slow run is running, so tests cancel at a known point.
func slowFromRun(t *testing.T, n int) (command, started string) {
	t.Helper()
	dir := t.TempDir()
	counter, started := dir+"/counter", dir+"/started"
	command = fmt.Sprintf(
		`echo x >> '%s'; if [ "$(wc -l < '%s' | tr -d ' ')" -ge %d ]; then touch '%s'; sleep 5; fi`,
		counter, counter, n, started)
	return command, started
}

// cancelOnceExists cancels ctx as soon as path exists, or after a timeout so a
// broken test fails instead of hanging.
func cancelOnceExists(path string, cancel context.CancelFunc) {
	go func() {
		defer cancel()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(path); err == nil {
				return
			}
		}
	}()
}

func TestExecuteReportsCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	tests := []struct {
		name          string
		times         int
		slowFrom      int // first run that sleeps; 0 cancels before Execute starts
		wantCompleted int
	}{
		{name: "before the first run", times: 3, slowFrom: 0, wantCompleted: 0},
		{name: "during the first run", times: 3, slowFrom: 1, wantCompleted: 1},
		{name: "during a middle run", times: 3, slowFrom: 2, wantCompleted: 2},
		{name: "during the last run", times: 3, slowFrom: 3, wantCompleted: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			command := "true"
			if tt.slowFrom == 0 {
				cancel()
			} else {
				var started string
				command, started = slowFromRun(t, tt.slowFrom)
				cancelOnceExists(started, cancel)
			}

			handler := &countingHandler{}
			cfg := &domain.RunConfig{Command: []string{command}, Times: tt.times}

			err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(ctx, cfg, handler)

			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Execute returned %v, want context.Canceled", err)
			}
			if handler.finished != 1 {
				t.Errorf("OnFinish called %d times, want 1", handler.finished)
			}
			if handler.completed != tt.wantCompleted {
				t.Errorf("OnComplete called %d times, want %d", handler.completed, tt.wantCompleted)
			}
		})
	}
}

// captureStdout returns what fn writes to os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	out := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		out <- string(b)
	}()

	fn()
	w.Close()
	return <-out
}

func TestExecuteCancelledJSONPrintsCollectedResults(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	// Run 1 finishes, run 2 is cancelled mid-flight, run 3 never starts.
	command, started := slowFromRun(t, 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelOnceExists(started, cancel)

	cfg := &domain.RunConfig{Command: []string{command}, Times: 3, Format: domain.FormatJSON}

	var err error
	out := captureStdout(t, func() {
		err = NewSequentialExecutor(infra.NewCommandRunner()).Execute(ctx, cfg, ui.NewJSONFormatter(cfg))
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute returned %v, want context.Canceled", err)
	}
	var got struct {
		Results []ui.ResultJSON `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v: %q", err, out)
	}
	if len(got.Results) != 2 {
		t.Fatalf("got %d results, want 2: %+v", len(got.Results), got.Results)
	}
	if first := got.Results[0]; first.ID != 1 || !first.Success {
		t.Errorf("run 1 = %+v, want a successful run", first)
	}
	if second := got.Results[1]; second.ID != 2 || second.Success || second.Error != "cancelled" {
		t.Errorf("run 2 = %+v, want a cancelled run", second)
	}
}

func TestExecuteCancelledJSONLKeepsCompletedRecords(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	// Run 1 finishes, run 2 is cancelled mid-flight, run 3 never starts.
	command, started := slowFromRun(t, 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelOnceExists(started, cancel)

	out := &syncBuffer{}
	cfg := &domain.RunConfig{Command: []string{command}, Times: 3, Format: domain.FormatJSONL}

	err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(ctx, cfg, ui.NewJSONLFormatter(out))

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute returned %v, want context.Canceled", err)
	}
	lines := runRecordLines(out.String())
	if len(lines) != 2 {
		t.Fatalf("got %d run lines, want 2: %q", len(lines), out.String())
	}
	for i, line := range lines {
		var rec ui.RunRecordJSONL
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("line %d is not valid JSON: %v: %q", i+1, err, line)
		}
		cancelled := i == 1
		if rec.Type != ui.RecordTypeRun || rec.ID != i+1 || rec.Success == cancelled || (rec.Error == "cancelled") != cancelled {
			t.Errorf("line %d: unexpected record %+v", i+1, rec)
		}
	}
}

func TestExecuteReturnsNilWhenNotCancelled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	handler := &countingHandler{}
	cfg := &domain.RunConfig{Command: []string{"true"}, Times: 2}

	if err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(context.Background(), cfg, handler); err != nil {
		t.Fatalf("Execute returned %v, want nil", err)
	}
	if handler.completed != 2 || handler.finished != 1 {
		t.Errorf("completed=%d finished=%d, want 2 and 1", handler.completed, handler.finished)
	}
}

// collectHandler records every result, safe for concurrent runs.
type collectHandler struct {
	mu        sync.Mutex
	completed []domain.RunResult
	finished  int
}

func (h *collectHandler) OnStart(int) {}
func (h *collectHandler) OnComplete(r domain.RunResult) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.completed = append(h.completed, r)
}
func (h *collectHandler) OnFinish() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.finished++
}
func (h *collectHandler) GetOutputWriters(int) (io.Writer, io.Writer) { return nil, nil }

func TestParallelRunsEveryRunOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}
	const times = 12
	h := &collectHandler{}
	cfg := &domain.RunConfig{Command: []string{"sleep 0.05"}, Times: times, Jobs: 4}

	if err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(context.Background(), cfg, h); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	seen := map[int]int{}
	for _, r := range h.completed {
		seen[r.ID]++
	}
	if len(h.completed) != times || len(seen) != times {
		t.Fatalf("got %d completions covering %d ids, want %d each once", len(h.completed), len(seen), times)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("run %d completed %d times", id, n)
		}
	}
	if h.finished != 1 {
		t.Errorf("OnFinish called %d times, want 1", h.finished)
	}
}

func TestParallelRunsOverlap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}
	h := &collectHandler{}
	cfg := &domain.RunConfig{Command: []string{"sleep 0.5"}, Times: 4, Jobs: 4}

	start := time.Now()
	if err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(context.Background(), cfg, h); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Errorf("4 runs of 0.5s with 4 jobs took %v; they did not overlap", elapsed)
	}
}

func TestStopOnErrorEndsBatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}
	h := &collectHandler{}
	// Every run fails, so with one job exactly one run should happen.
	cfg := &domain.RunConfig{Command: []string{"exit 1"}, Times: 5, Jobs: 1, StopOnError: true}

	err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(context.Background(), cfg, h)
	if !errors.Is(err, ErrStoppedEarly) {
		t.Fatalf("Execute returned %v, want ErrStoppedEarly", err)
	}
	if len(h.completed) != 1 {
		t.Errorf("got %d runs, want 1", len(h.completed))
	}
	if h.finished != 1 {
		t.Errorf("OnFinish called %d times, want 1", h.finished)
	}
}

func TestWithoutStopOnErrorAllRunsHappen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}
	h := &collectHandler{}
	cfg := &domain.RunConfig{Command: []string{"exit 1"}, Times: 3}

	if err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(context.Background(), cfg, h); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(h.completed) != 3 {
		t.Errorf("got %d runs, want 3", len(h.completed))
	}
}
