package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPyramidCommandValidation(t *testing.T) {
	fixture := commandFixturePath(t, "render.nc")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "input required", args: []string{"pyramid", "--output", "tiles", "--min-zoom", "0", "--max-zoom", "0"}, want: "--input is required"},
		{name: "output required", args: []string{"pyramid", "--input", fixture, "--min-zoom", "0", "--max-zoom", "0"}, want: "--output is required"},
		{name: "unsupported palette", args: []string{"pyramid", "--input", fixture, "--output", "tiles", "--palette", "unknown", "--min-zoom", "0", "--max-zoom", "0"}, want: "unsupported palette"},
		{name: "missing dataset", args: []string{"pyramid", "--input", "missing.nc", "--output", "tiles", "--min-zoom", "0", "--max-zoom", "0"}, want: "open dataset"},
		{name: "missing variable", args: []string{"pyramid", "--input", fixture, "--output", "tiles", "--variable", "missing", "--min-zoom", "0", "--max-zoom", "0"}, want: "decode frame"},
		{name: "invalid time index", args: []string{"pyramid", "--input", fixture, "--output", "tiles", "--time-index", "1", "--min-zoom", "0", "--max-zoom", "0"}, want: "decode frame"},
		{name: "invalid zoom range", args: []string{"pyramid", "--input", fixture, "--output", "tiles", "--min-zoom", "2", "--max-zoom", "1"}, want: "invalid zoom range"},
		{name: "too many workers", args: []string{"pyramid", "--input", fixture, "--output", "tiles", "--workers", "257", "--min-zoom", "0", "--max-zoom", "0"}, want: "invalid worker count"},
		{name: "unsupported tile size", args: []string{"pyramid", "--input", fixture, "--output", "tiles", "--size", "128", "--min-zoom", "0", "--max-zoom", "0"}, want: "unsupported tile size 128"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prepareCommandTest(t)
			_, _, err := executeForecastCommand(t, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("pyramid command error = %v, want text %q", err, tt.want)
			}
		})
	}
}

func TestPyramidCommandWritesTilesAndSummary(t *testing.T) {
	prepareCommandTest(t)
	output := filepath.Join(t.TempDir(), "pyramid")
	stdout, stderr, err := executeForecastCommand(
		t,
		"pyramid",
		"--input", commandFixturePath(t, "render.nc"),
		"--output", output,
		"--variable", "tcc",
		"--time-index", "0",
		"--min-zoom", "0",
		"--max-zoom", "0",
		"--workers", "2",
		"--size", "256",
	)
	if err != nil {
		t.Fatalf("pyramid command error = %v; stderr=%q", err, stderr)
	}
	data, err := os.ReadFile(filepath.Join(output, "0", "0", "0.webp"))
	if err != nil {
		t.Fatalf("read generated pyramid tile: %v", err)
	}
	if len(data) < 16 || string(data[:4]) != "RIFF" || string(data[8:16]) != "WEBPVP8L" {
		t.Fatalf("generated pyramid tile is not lossless WebP: %q", data[:min(16, len(data))])
	}
	for _, want := range []string{
		"Variable:    tcc",
		"Time index:  0",
		"Source grid: 3x2",
		"Workers:     2",
		"Tile size:   256",
		"z=0  x=0..0 y=0..0 tiles=1",
		"Total candidates: 1",
		"Written:     1",
		"Skipped:     0",
		"Output:      " + output,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("pyramid summary %q does not contain %q", stdout, want)
		}
	}
}

func TestPyramidCommandWriterFailureAndCancellation(t *testing.T) {
	prepareCommandTest(t)
	blockingPath := filepath.Join(t.TempDir(), "output-is-a-file")
	if err := os.WriteFile(blockingPath, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := executeForecastCommand(
		t,
		"pyramid",
		"--input", commandFixturePath(t, "render.nc"),
		"--output", blockingPath,
		"--min-zoom", "0",
		"--max-zoom", "0",
	)
	if err == nil || !strings.Contains(err.Error(), "create filesystem writer") {
		t.Errorf("pyramid command with blocked output error = %v, want filesystem writer error", err)
	}

	prepareCommandTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	output := filepath.Join(t.TempDir(), "canceled")
	cmd := newRootCommand()
	cmd.SetArgs([]string{"pyramid", "--input", commandFixturePath(t, "render.nc"), "--output", output, "--min-zoom", "0", "--max-zoom", "0"})
	cmd.SetContext(ctx)
	var stdout, stderr strings.Builder
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	err = cmd.Execute()
	if !errors.Is(err, context.Canceled) {
		t.Errorf("canceled pyramid command error = %v, want context.Canceled", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("canceled pyramid command printed output before checking context: %q", stdout.String())
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("canceled pyramid output stat error = %v, want output directory absent", statErr)
	}
}
