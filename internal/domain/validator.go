package domain

import (
	"errors"
	"fmt"
	"os"
)

type ConfigValidator struct{}

func NewConfigValidator() *ConfigValidator {
	return &ConfigValidator{}
}

func validateFormat(format OutputFormat) error {
	switch format {
	case FormatRaw, FormatJSON, FormatJSONL, FormatTUI:
		return nil
	default:
		return fmt.Errorf("invalid output format: %s (valid formats: tui, json, jsonl, raw)", format)
	}
}

func validateVerbosity(verbosity VerbosityLevel) error {
	switch verbosity {
	case VerbositySilent, VerbosityNormal, VerbosityVerbose:
		return nil
	default:
		return fmt.Errorf("invalid verbosity level: %s (valid levels: silent, normal, verbose)", verbosity)
	}
}

// ErrWorkDir reports a working directory that does not exist or is not a
// directory. It is a runtime condition rather than a bad argument.
var ErrWorkDir = errors.New("invalid working directory")

func validateWorkDir(dir string) error {
	if dir == "" {
		return nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrWorkDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", ErrWorkDir, dir)
	}
	return nil
}

// Validate checks a RunConfig before any command runs.
func (v *ConfigValidator) Validate(cfg *RunConfig) error {
	if len(cfg.Command) == 0 {
		return errors.New("command cannot be empty")
	}

	if cfg.Times < 1 {
		return errors.New("times must be at least 1")
	}

	if cfg.Jobs < 0 {
		return errors.New("jobs cannot be negative")
	}

	if cfg.Timeout < 0 {
		return errors.New("timeout cannot be negative")
	}

	if err := validateWorkDir(cfg.WorkDir); err != nil {
		return err
	}

	if err := validateFormat(cfg.Format); err != nil {
		return err
	}

	if err := validateVerbosity(cfg.Verbosity); err != nil {
		return err
	}

	return nil
}
