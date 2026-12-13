package domain

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateFormatAcceptsKnownFormats(t *testing.T) {
	for _, format := range []OutputFormat{FormatTUI, FormatJSON, FormatJSONL, FormatRaw} {
		if err := validateFormat(format); err != nil {
			t.Errorf("validateFormat(%q) returned error: %v", format, err)
		}
	}
}

func TestValidateFormatRejectsUnknownFormat(t *testing.T) {
	err := validateFormat(OutputFormat("xml"))
	if err == nil {
		t.Fatal("validateFormat(\"xml\") returned nil, want error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "xml") {
		t.Errorf("error %q does not mention the rejected format", msg)
	}
	for _, valid := range []string{"tui", "json", "jsonl", "raw"} {
		if !strings.Contains(msg, valid) {
			t.Errorf("error %q does not list valid format %q", msg, valid)
		}
	}
}

func TestValidateAcceptsJSONLConfig(t *testing.T) {
	cfg := &RunConfig{
		Command:   []string{"echo", "hi"},
		Times:     1,
		Verbosity: VerbosityNormal,
		Format:    FormatJSONL,
	}
	if err := NewConfigValidator().Validate(cfg); err != nil {
		t.Fatalf("Validate returned error for jsonl config: %v", err)
	}
}

func validConfig() *RunConfig {
	return &RunConfig{
		Command:   []string{"echo", "hi"},
		Times:     1,
		Verbosity: VerbosityNormal,
		Format:    FormatRaw,
	}
}

func TestValidateRejectsBadNumbersAndTimeouts(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*RunConfig)
	}{
		{name: "negative jobs", mutate: func(c *RunConfig) { c.Jobs = -1 }},
		{name: "negative timeout", mutate: func(c *RunConfig) { c.Timeout = -time.Second }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(cfg)
			if err := NewConfigValidator().Validate(cfg); err == nil {
				t.Error("Validate returned nil, want error")
			}
		})
	}
}

func TestValidateAcceptsZeroJobsAsDefault(t *testing.T) {
	cfg := validConfig()
	cfg.Jobs = 0
	if err := NewConfigValidator().Validate(cfg); err != nil {
		t.Errorf("Validate returned error for default jobs: %v", err)
	}
}

func TestValidateWorkDir(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		workdir string
		wantErr bool
	}{
		{name: "empty means current directory", workdir: ""},
		{name: "existing directory", workdir: dir},
		{name: "missing directory", workdir: filepath.Join(dir, "nope"), wantErr: true},
		{name: "a file, not a directory", workdir: file, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.WorkDir = tt.workdir
			err := NewConfigValidator().Validate(cfg)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, ErrWorkDir) {
				t.Errorf("error %v does not wrap ErrWorkDir", err)
			}
		})
	}
}
