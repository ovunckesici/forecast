package cli

import (
	"context"
	"errors"
	"forecast/internal/pipeline"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"forecast/internal/decoder/netcdf"
)

func openRenderFrame(t *testing.T) (*netcdf.Dataset, *netcdf.Frame) {
	t.Helper()
	dataset, err := netcdf.Open(commandFixturePath(t, "render.nc"))
	if err != nil {
		t.Fatalf("open render fixture: %v", err)
	}
	t.Cleanup(func() {
		if err := dataset.Close(); err != nil {
			t.Errorf("close render fixture: %v", err)
		}
	})
	frame, err := dataset.ReadFrame("tcc", 0)
	if err != nil {
		t.Fatalf("read render fixture frame: %v", err)
	}
	return dataset, frame
}

func TestLoadRegularGrid(t *testing.T) {
	dataset, frame := openRenderFrame(t)
	got, err := pipeline.LoadRegularGrid(dataset, frame)
	if err != nil {
		t.Fatalf("pipeline.LoadRegularGrid() error = %v", err)
	}
	if x, y, ok := got.GridPosition(110, 15); !ok || x != 1 || y != 0.5 {
		t.Errorf("grid position at (110,15) = (%g,%g,%v), want (1,0.5,true)", x, y, ok)
	}
	if value, ok := got.Sample(110, 15); !ok || value != 0.5 {
		t.Errorf("sample at (110,15) = (%g,%v), want (0.5,true)", value, ok)
	}
}

func TestLoadRegularGridErrors(t *testing.T) {
	if got, err := pipeline.LoadRegularGrid(nil, &netcdf.Frame{}); !errors.Is(err, netcdf.ErrInvalidFrameDimensions) || got != nil {
		t.Errorf("pipeline.LoadRegularGrid() with missing dimensions = (%v,%v), want nil and ErrInvalidFrameDimensions", got, err)
	}

	dataset, frame := openRenderFrame(t)
	t.Run("frame coordinate dimensions disagree", func(t *testing.T) {
		copy := *frame
		copy.Width++
		if got, err := pipeline.LoadRegularGrid(dataset, &copy); err == nil || !strings.Contains(err.Error(), "coordinate dimensions do not match frame") || got != nil {
			t.Errorf("pipeline.LoadRegularGrid() mismatch = (%v,%v), want dimension mismatch", got, err)
		}
	})
	t.Run("missing latitude coordinate", func(t *testing.T) {
		copy := *frame
		copy.Variable.Dimensions = append([]netcdf.Dimension(nil), frame.Variable.Dimensions...)
		copy.Variable.Dimensions[1].Name = "missing_latitude"
		if got, err := pipeline.LoadRegularGrid(dataset, &copy); err == nil || !strings.Contains(err.Error(), "read latitudes") || got != nil {
			t.Errorf("pipeline.LoadRegularGrid() missing latitude = (%v,%v), want wrapped coordinate error", got, err)
		}
	})
}

func TestTileCommandValidation(t *testing.T) {
	prepareCommandTest(t)
	fixture := commandFixturePath(t, "render.nc")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "input required", args: []string{"tile", "--output", "tile.webp", "--zoom", "0", "--x", "0", "--y", "0"}, want: "--input is required"},
		{name: "output required", args: []string{"tile", "--input", fixture, "--zoom", "0", "--x", "0", "--y", "0"}, want: "--output is required"},
		{name: "webp extension required", args: []string{"tile", "--input", fixture, "--output", "tile.png", "--zoom", "0", "--x", "0", "--y", "0"}, want: "output must have .webp extension"},
		{name: "xyz must be valid", args: []string{"tile", "--input", fixture, "--output", "tile.webp", "--zoom", "-1", "--x", "0", "--y", "0"}, want: "invalid zoom level"},
		{name: "palette must be supported", args: []string{"tile", "--input", fixture, "--output", "tile.webp", "--zoom", "0", "--x", "0", "--y", "0", "--palette", "unknown"}, want: "unsupported palette"},
		{name: "dataset must exist", args: []string{"tile", "--input", "missing.nc", "--output", "tile.webp", "--zoom", "0", "--x", "0", "--y", "0"}, want: "open dataset"},
		{name: "variable must exist", args: []string{"tile", "--input", fixture, "--output", "tile.webp", "--zoom", "0", "--x", "0", "--y", "0", "--variable", "missing"}, want: "decode frame"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := executeForecastCommand(t, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("tile command error = %v, want text %q", err, tt.want)
			}
		})
	}
}

func TestTileCommandGeneratesWebPAndSummary(t *testing.T) {
	prepareCommandTest(t)
	outputPath := filepath.Join(t.TempDir(), "nested", "forecast.webp")
	stdout, stderr, err := executeForecastCommand(
		t,
		"tile",
		"--input", commandFixturePath(t, "render.nc"),
		"--output", outputPath,
		"--zoom", "0",
		"--x", "0",
		"--y", "0",
		"--size", "256",
	)
	if err != nil {
		t.Fatalf("tile command error = %v; stderr=%q", err, stderr)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read generated tile: %v", err)
	}
	if len(data) < 16 || string(data[:4]) != "RIFF" || string(data[8:16]) != "WEBPVP8L" {
		t.Fatalf("generated file does not have a lossless WebP header: %q", data[:min(16, len(data))])
	}
	for _, want := range []string{"Tile:        0/0/0", "Variable:    tcc", "Time index:  0", "Size:        256x256", "North:       85.051129", "South:       -85.051129", "Coverage:", "Output:      " + outputPath} {
		if !strings.Contains(stdout, want) {
			t.Errorf("tile summary %q does not contain %q", stdout, want)
		}
	}
	var validPixels int
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "Valid pixels:") {
			fields := strings.Fields(line)
			if len(fields) == 3 {
				validPixels, err = strconv.Atoi(fields[2])
				if err != nil {
					t.Fatalf("parse valid pixel count %q: %v", fields[2], err)
				}
			}
		}
	}
	if validPixels == 0 {
		t.Errorf("tile summary reported no sampled pixels: %q", stdout)
	}
}

func TestTileCommandCancellation(t *testing.T) {
	prepareCommandTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	outputPath := filepath.Join(t.TempDir(), "canceled.webp")
	cmd := newRootCommand()
	cmd.SetArgs([]string{"tile", "--input", commandFixturePath(t, "render.nc"), "--output", outputPath, "--zoom", "0", "--x", "0", "--y", "0"})
	cmd.SetContext(ctx)
	var stdout, stderr strings.Builder
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	err := cmd.Execute()
	if !errors.Is(err, context.Canceled) || stdout.Len() != 0 {
		t.Errorf("canceled tile command = (stdout=%q, err=%v), want context cancellation and no summary", stdout.String(), err)
	}
	if _, statErr := os.Stat(outputPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("canceled tile output stat error = %v, want file absent", statErr)
	}
}
