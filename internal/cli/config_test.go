package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestConfigCommands(t *testing.T) {
	prepareCommandTest(t)
	t.Run("validate prints success", func(t *testing.T) {
		stdout, stderr, err := executeForecastCommand(t, "config", "validate")
		if err != nil {
			t.Fatalf("config validate error = %v; stderr=%q", err, stderr)
		}
		if stdout != "config is valid\n" {
			t.Errorf("config validate output = %q, want %q", stdout, "config is valid\n")
		}
	})

	t.Run("show prints effective values", func(t *testing.T) {
		t.Setenv("FORECAST_APP_NAME", "cli-test")
		stdout, stderr, err := executeForecastCommand(t, "config", "show")
		if err != nil {
			t.Fatalf("config show error = %v; stderr=%q", err, stderr)
		}
		var result struct {
			App struct {
				Name string
			} `json:"app"`
			Storage struct {
				RawDir string
			} `json:"storage"`
			Ingestion struct {
				StableChecks int
			} `json:"ingestion"`
		}
		if err := json.Unmarshal([]byte(stdout), &result); err != nil {
			t.Fatalf("decode config show JSON: %v", err)
		}
		if result.App.Name != "cli-test" || result.Storage.RawDir != "./testdata" || result.Ingestion.StableChecks != 3 {
			t.Errorf("config show values = %#v, want overridden name and defaults", result)
		}
	})

	t.Run("invalid configuration is reported", func(t *testing.T) {
		t.Setenv("FORECAST_LOG_FORMAT", "xml")
		stdout, _, err := executeForecastCommand(t, "config", "validate")
		if err == nil || !strings.Contains(err.Error(), "log.format") || stdout != "" {
			t.Errorf("config validate invalid configuration = (%q, %v), want format validation error and no output", stdout, err)
		}
	})

	t.Run("show reports invalid configuration", func(t *testing.T) {
		t.Setenv("FORECAST_LOG_FORMAT", "xml")
		stdout, _, err := executeForecastCommand(t, "config", "show")
		if err == nil || !strings.Contains(err.Error(), "could not load config") || stdout != "" {
			t.Errorf("config show invalid configuration = (%q, %v), want load error and no output", stdout, err)
		}
	})

	t.Run("validate reports output writer errors", func(t *testing.T) {
		wantErr := errors.New("write failed")
		cmd := newRootCommand()
		cmd.SetArgs([]string{"config", "validate"})
		cmd.SetOut(testErrorWriter{err: wantErr})
		if err := cmd.Execute(); !errors.Is(err, wantErr) {
			t.Errorf("config validate error = %v, want writer error", err)
		}
	})

	t.Run("show reports output writer errors", func(t *testing.T) {
		wantErr := errors.New("write failed")
		cmd := newRootCommand()
		cmd.SetArgs([]string{"config", "show"})
		cmd.SetOut(testErrorWriter{err: wantErr})
		if err := cmd.Execute(); !errors.Is(err, wantErr) {
			t.Errorf("config show error = %v, want writer error", err)
		}
	})
}
