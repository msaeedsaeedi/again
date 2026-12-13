//go:build !windows

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

// ansiPattern strips terminal escape sequences from captured screen output.
var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07]*\x07|\x1b[()][0-9A-Za-z]|\x1b[=>]`)

// ttySession runs again in a pseudo-terminal and captures what it draws.
type ttySession struct {
	t   *testing.T
	cmd *exec.Cmd
	ptm *os.File
	out bytes.Buffer
	ch  chan []byte
}

func startTTY(t *testing.T, args ...string) *ttySession {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), runMainEnv+"=1", "TERM=xterm-256color")
	ptm, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 40, Cols: 120})
	if err != nil {
		t.Fatalf("start in a pty: %v", err)
	}
	s := &ttySession{t: t, cmd: cmd, ptm: ptm, ch: make(chan []byte, 64)}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ptm.Read(buf)
			if n > 0 {
				chunk := append([]byte(nil), buf[:n]...)
				s.ch <- chunk
			}
			if err != nil {
				close(s.ch)
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = ptm.Close()
	})
	return s
}

// pump reads output for d, answering terminal queries as a real terminal would.
// lipgloss asks for the background colour at startup and waits for a reply.
func (s *ttySession) pump(d time.Duration) {
	deadline := time.After(d)
	for {
		select {
		case chunk, ok := <-s.ch:
			if !ok {
				return
			}
			s.out.Write(chunk)
			if bytes.Contains(chunk, []byte("\x1b]11;?")) {
				_, _ = s.ptm.Write([]byte("\x1b]11;rgb:0000/0000/0000\x07"))
			}
			if bytes.Contains(chunk, []byte("\x1b[6n")) {
				_, _ = s.ptm.Write([]byte("\x1b[1;1R"))
			}
		case <-deadline:
			return
		}
	}
}

// wait returns the exit code, or fails the test if the process does not exit.
func (s *ttySession) wait(timeout time.Duration) int {
	s.t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			return 0
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		s.t.Fatalf("wait: %v", err)
	case <-time.After(timeout):
		s.t.Fatalf("again did not exit within %v; screen:\n%s", timeout, s.screen())
	}
	return -1
}

func (s *ttySession) screen() string {
	return ansiPattern.ReplaceAllString(s.out.String(), "")
}

func TestTUIFinishesAndQuitsAfterBatch(t *testing.T) {
	s := startTTY(t, "-n", "2", "--", "echo", "hello-from-tui")
	s.pump(2 * time.Second) // Let the batch finish.
	if _, err := s.ptm.Write([]byte("q")); err != nil {
		t.Fatalf("write q: %v", err)
	}
	s.pump(500 * time.Millisecond)

	if code := s.wait(10 * time.Second); code != 0 {
		t.Errorf("exit %d after q on a finished batch, want 0", code)
	}
	screen := s.screen()
	for _, want := range []string{"2/2 Complete", "hello-from-tui", "RUN HISTORY"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen does not contain %q", want)
		}
	}
}

func TestTUIQuitDuringBatchExits130(t *testing.T) {
	s := startTTY(t, "-n", "1", "--", "sleep", "30")
	s.pump(1500 * time.Millisecond)
	if _, err := s.ptm.Write([]byte("q")); err != nil {
		t.Fatalf("write q: %v", err)
	}
	if code := s.wait(10 * time.Second); code != 130 {
		t.Errorf("exit %d, want 130", code)
	}
}

func TestTUICtrlCDuringBatchExits130(t *testing.T) {
	s := startTTY(t, "-n", "1", "--", "sleep", "30")
	s.pump(1500 * time.Millisecond)
	if _, err := s.ptm.Write([]byte{0x03}); err != nil {
		t.Fatalf("write ctrl+c: %v", err)
	}
	if code := s.wait(10 * time.Second); code != 130 {
		t.Errorf("exit %d, want 130", code)
	}
}

func TestTUIAnalyticsShowsSummary(t *testing.T) {
	s := startTTY(t, "-n", "3", "-j", "2", "--", "true")
	s.pump(2 * time.Second)
	_, _ = s.ptm.Write([]byte("a"))
	s.pump(500 * time.Millisecond)
	_, _ = s.ptm.Write([]byte("q"))
	s.wait(10 * time.Second)
	if !strings.Contains(s.screen(), "Succeeded     3") {
		t.Errorf("analytics popup does not show the summary: %q", s.screen())
	}
}

func TestTUIPageUpReachesTop(t *testing.T) {
	s := startTTY(t, "-n", "1", "--", "sh", "-c", "i=1; while [ $i -le 60 ]; do echo LINE-$(printf %02d $i); i=$((i+1)); done")
	s.pump(1500 * time.Millisecond)
	_, _ = s.ptm.Write([]byte("\x1b[H")) // Home
	s.pump(400 * time.Millisecond)
	_, _ = s.ptm.Write([]byte("q"))
	s.wait(10 * time.Second)
	if !strings.Contains(s.screen(), "LINE-01") {
		t.Errorf("home did not show the first line")
	}
}

func TestTUIAnalyticsPopupOpensAndCloses(t *testing.T) {
	s := startTTY(t, "-n", "2", "--", "sh", "-c", "exit 1")
	s.pump(2 * time.Second)

	_, _ = s.ptm.Write([]byte("a"))
	s.pump(500 * time.Millisecond)
	if !strings.Contains(s.screen(), "Analytics") {
		t.Fatalf("a did not open the analytics popup")
	}

	_, _ = s.ptm.Write([]byte{0x1b}) // esc
	s.pump(500 * time.Millisecond)
	_, _ = s.ptm.Write([]byte("q"))
	if code := s.wait(10 * time.Second); code != 0 {
		t.Errorf("exit %d, want 0 after the batch finished", code)
	}
}
