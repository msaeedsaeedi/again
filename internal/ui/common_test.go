package ui

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/msaeedsaeedi/again/internal/domain"
)

func TestEncodeOutputValidUTF8(t *testing.T) {
	text, b64 := encodeOutput([]byte("héllo\n"))
	if text != "héllo\n" || b64 != "" {
		t.Errorf("encodeOutput = (%q, %q), want text only", text, b64)
	}
}

func TestEncodeOutputInvalidUTF8KeepsExactBytes(t *testing.T) {
	raw := []byte("a\xffb\n")
	text, b64 := encodeOutput(raw)
	if text != "a�b\n" {
		t.Errorf("text = %q, want the lossy form", text)
	}
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("base64 does not decode: %v", err)
	}
	if string(decoded) != string(raw) {
		t.Errorf("decoded base64 = %q, want %q", decoded, raw)
	}
}

func TestNewResultJSONBase64OnlyWhenNeeded(t *testing.T) {
	valid := newResultJSON(domain.RunResult{ID: 1, Stdout: []byte("ok")})
	if valid.StdoutBase64 != "" || valid.Stdout != "ok" {
		t.Errorf("valid output: %+v", valid)
	}
	bad := newResultJSON(domain.RunResult{ID: 2, Stderr: []byte{0xfe}})
	if bad.StderrBase64 == "" {
		t.Errorf("invalid output has no stderr_base64: %+v", bad)
	}
}

func TestDurationMs(t *testing.T) {
	if got := durationMs(1500 * time.Microsecond); got != 1.5 {
		t.Errorf("durationMs = %v, want 1.5", got)
	}
}
