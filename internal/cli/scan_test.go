package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forecast/internal/domain"
)

func TestScanCommandOutputsAndOptions(t *testing.T) {
	base := prepareCommandTest(t)
	write := func(name string, data []byte) {
		t.Helper()
		path := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", path, err)
		}
	}
	write("direct.NC", []byte("abc"))
	write("nested/forecast.grib2", []byte("12345"))
	write("ignored.txt", []byte("skip"))

	t.Run("non-recursive JSON scan", func(t *testing.T) {
		stdout, stderr, err := executeForecastCommand(t, "scan", "--directory", base, "--recursive=false", "--output=json")
		if err != nil {
			t.Fatalf("scan error = %v; stderr=%q", err, stderr)
		}
		var result scanResult
		if err := json.Unmarshal([]byte(stdout), &result); err != nil {
			t.Fatalf("decode scan JSON: %v", err)
		}
		if result.Directory != base || result.Count != 1 || result.TotalBytes != 3 || len(result.Files) != 1 {
			t.Fatalf("scan result = %#v, want one direct 3-byte file", result)
		}
		if result.Files[0].Path != "direct.NC" || result.Files[0].Extension != ".nc" || result.Files[0].Size != 3 {
			t.Errorf("candidate = %#v, want normalized extension and direct path", result.Files[0])
		}
		if result.DurationMs < 0 {
			t.Errorf("duration_ms = %d, want non-negative", result.DurationMs)
		}
	})

	t.Run("recursive table scan", func(t *testing.T) {
		stdout, stderr, err := executeForecastCommand(t, "scan", "--directory", base, "--output=table")
		if err != nil {
			t.Fatalf("scan error = %v; stderr=%q", err, stderr)
		}
		for _, want := range []string{"PATH", "EXTENSION", "SIZE", "direct.NC", "nested/forecast.grib2", "Files: 2", "Total size: 8 B"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table output %q does not contain %q", stdout, want)
			}
		}
	})
}

func TestScanCommandErrors(t *testing.T) {
	base := prepareCommandTest(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "unsupported output", args: []string{"scan", "--directory", base, "--output=xml"}, want: "invalid output format"},
		{name: "empty directory override", args: []string{"scan", "--directory="}, want: "--directory is required"},
		{name: "missing directory", args: []string{"scan", "--directory", filepath.Join(base, "missing")}, want: "open root directory"},
		{name: "extra argument", args: []string{"scan", "unexpected"}, want: "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _, err := executeForecastCommand(t, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("scan error = %v, want text %q (stdout=%q)", err, tt.want, stdout)
			}
		})
	}
}

func TestPrintScanResultAndFormatBytes(t *testing.T) {
	modifiedAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.FixedZone("offset", 3600))
	result := scanResult{
		Directory:  "/data",
		Count:      1,
		TotalBytes: 1024,
		DurationMs: 8,
		Files:      []domain.FileCandidate{{Path: "a.nc", Extension: ".nc", Size: 1024, ModifiedAt: modifiedAt}},
	}
	var output strings.Builder
	if err := printScanResult(&output, result, "table"); err != nil {
		t.Fatalf("printScanResult(table) error = %v", err)
	}
	for _, want := range []string{"a.nc", "1.00 KiB", "2026-01-02T02:04:05Z", "Files: 1", "Duration: 8 ms"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("table output %q does not contain %q", output.String(), want)
		}
	}

	wantErr := errors.New("write failed")
	if err := printScanResult(testErrorWriter{err: wantErr}, result, "json"); !errors.Is(err, wantErr) {
		t.Errorf("printScanResult(json) error = %v, want writer error", err)
	}
	if err := printScanResult(testErrorWriter{err: wantErr}, result, "table"); !errors.Is(err, wantErr) {
		t.Errorf("printScanResult(table) error = %v, want writer error", err)
	}
	lateWriter := &failOnWrite{failAt: 2, err: wantErr}
	if err := printScanTable(lateWriter, result); !errors.Is(err, wantErr) {
		t.Errorf("printScanTable(summary writer failure) error = %v, want writer error", err)
	}
	if err := printScanResult(&output, result, "invalid"); err == nil || !strings.Contains(err.Error(), "unsupported output format") {
		t.Errorf("printScanResult(invalid) error = %v, want unsupported format", err)
	}

	for _, tt := range []struct {
		size int64
		want string
	}{
		{size: -1, want: "-1 B"},
		{size: 0, want: "0 B"},
		{size: 1023, want: "1023 B"},
		{size: 1024, want: "1.00 KiB"},
		{size: 1024 * 1024, want: "1.00 MiB"},
		{size: 1 << 60, want: "1.00 EiB"},
	} {
		if got := formatBytes(tt.size); got != tt.want {
			t.Errorf("formatBytes(%d) = %q, want %q", tt.size, got, tt.want)
		}
	}
}

func TestRunScanCancellation(t *testing.T) {
	base := prepareCommandTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd := newRootCommand()
	cmd.SetArgs([]string{"scan", "--directory", base, "--output=json"})
	cmd.SetContext(ctx)
	var output, stderr strings.Builder
	cmd.SetOut(&output)
	cmd.SetErr(&stderr)
	err := cmd.Execute()
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "scan:") || output.Len() != 0 {
		t.Errorf("canceled scan = (output=%q, err=%v), want wrapped context cancellation and no output", output.String(), err)
	}
}

type failOnWrite struct {
	calls  int
	failAt int
	err    error
}

func (w *failOnWrite) Write(data []byte) (int, error) {
	w.calls++
	if w.calls == w.failAt {
		return 0, w.err
	}
	return len(data), nil
}

func TestRunScanOutputWriterFailure(t *testing.T) {
	base := prepareCommandTest(t)
	if err := os.WriteFile(filepath.Join(base, "data.nc"), []byte("data"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	wantErr := errors.New("output unavailable")
	cmd := newRootCommand()
	cmd.SetArgs([]string{"scan", "--directory", base, "--output=json"})
	cmd.SetOut(testErrorWriter{err: wantErr})
	var stderr strings.Builder
	cmd.SetErr(&stderr)
	err := cmd.Execute()
	if !errors.Is(err, wantErr) {
		t.Errorf("scan command error = %v, want writer error", err)
	}
}
