package logger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forecast/internal/config"
)

func TestNewOutput(t *testing.T) {
	tests := []struct {
		name   string
		format string
	}{
		{name: "json", format: "json"},
		{name: "text", format: "text"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger, output := newTestLogger(t, tt.format, "info", false)
			logger.Info("hello", "key", "value")

			switch tt.format {
			case "json":
				var record map[string]any
				if err := json.Unmarshal(output.Bytes(), &record); err != nil {
					t.Fatalf("Unmarshal() error = %v; output = %q", err, output.String())
				}
				if got := record["msg"]; got != "hello" {
					t.Errorf("msg = %v, want hello", got)
				}
				if got := record["level"]; got != "INFO" {
					t.Errorf("level = %v, want INFO", got)
				}
				if got := record["key"]; got != "value" {
					t.Errorf("key = %v, want value", got)
				}
				timestamp, ok := record["time"].(string)
				if !ok {
					t.Fatalf("time = %v, want a timestamp string", record["time"])
				}
				if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil {
					t.Errorf("time %q is not a valid timestamp: %v", timestamp, err)
				}
			case "text":
				for _, want := range []string{"level=INFO", "msg=hello", "key=value"} {
					if !strings.Contains(output.String(), want) {
						t.Errorf("text output %q does not contain %q", output.String(), want)
					}
				}
			}
		})
	}
}

func TestNewLevelFiltering(t *testing.T) {
	levels := []struct {
		name      string
		threshold string
		want      []string
	}{
		{name: "debug", threshold: "debug", want: []string{"debug", "info", "warn", "error"}},
		{name: "info", threshold: "info", want: []string{"info", "warn", "error"}},
		{name: "warn", threshold: "warn", want: []string{"warn", "error"}},
		{name: "error", threshold: "error", want: []string{"error"}},
	}
	formats := []string{"json", "text"}

	for _, format := range formats {
		for _, level := range levels {
			t.Run(fmt.Sprintf("%s/%s", format, level.name), func(t *testing.T) {
				logger, output := newTestLogger(t, format, level.threshold, false)
				logger.Debug("debug")
				logger.Info("info")
				logger.Warn("warn")
				logger.Error("error")

				for _, message := range []string{"debug", "info", "warn", "error"} {
					wantPresent := contains(level.want, message)
					gotPresent := strings.Contains(output.String(), "msg="+message) || strings.Contains(output.String(), `"msg":"`+message+`"`)
					if gotPresent != wantPresent {
						t.Errorf("output contains message %q = %t, want %t; output = %q", message, gotPresent, wantPresent, output.String())
					}
				}
			})
		}
	}
}

func TestNewAddSource(t *testing.T) {
	for _, format := range []string{"json", "text"} {
		for _, addSource := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/add-source-%t", format, addSource), func(t *testing.T) {
				logger, output := newTestLogger(t, format, "info", addSource)
				emitInfo(logger)

				if format == "json" {
					var record map[string]any
					if err := json.Unmarshal(output.Bytes(), &record); err != nil {
						t.Fatalf("Unmarshal() error = %v; output = %q", err, output.String())
					}
					source, exists := record["source"]
					if exists != addSource {
						t.Fatalf("source field present = %t, want %t", exists, addSource)
					}
					if addSource {
						sourceFields, ok := source.(map[string]any)
						if !ok {
							t.Fatalf("source = %T, want object", source)
						}
						if got := filepath.Base(sourceFields["file"].(string)); got != "logger_test.go" {
							t.Errorf("source file = %q, want logger_test.go", got)
						}
						if got := sourceFields["function"]; got != "forecast/internal/logger.emitInfo" {
							t.Errorf("source function = %v, want forecast/internal/logger.emitInfo", got)
						}
						if got, ok := sourceFields["line"].(float64); !ok || got <= 0 {
							t.Errorf("source line = %v, want positive line number", sourceFields["line"])
						}
					}
				} else {
					got := strings.Contains(output.String(), "source=")
					if got != addSource {
						t.Errorf("text output has source = %t, want %t; output = %q", got, addSource, output.String())
					}
					if addSource && !strings.Contains(output.String(), "logger_test.go:") {
						t.Errorf("text output %q does not identify logger_test.go source", output.String())
					}
				}
			})
		}
	}
}

func TestNewInvalidConfig(t *testing.T) {
	tests := []struct {
		name    string
		level   string
		format  string
		wantErr string
	}{
		{name: "invalid level", level: "verbose", format: "json", wantErr: "failed to parse log level"},
		{name: "empty level", level: "", format: "json", wantErr: "failed to parse log level"},
		{name: "invalid format", level: "info", format: "yaml", wantErr: "unsupported log format: yaml"},
		{name: "empty format", level: "info", format: "", wantErr: "unsupported log format: "},
		{name: "invalid level precedes format", level: "verbose", format: "yaml", wantErr: "failed to parse log level"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger, err := New(config.LogConfig{Level: tt.level, Format: tt.format}, &bytes.Buffer{})
			if logger != nil {
				t.Errorf("New() logger = %v, want nil", logger)
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("New() error = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

func newTestLogger(t *testing.T, format, level string, addSource bool) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	var output bytes.Buffer
	logger, err := New(config.LogConfig{
		Level:     level,
		Format:    format,
		AddSource: addSource,
	}, &output)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return logger, &output
}

func emitInfo(logger *slog.Logger) {
	logger.Info("source check")
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
