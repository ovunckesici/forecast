package cli

import (
	"context"
	"errors"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forecast/internal/decoder/netcdf"
	"forecast/internal/rendering"
)

func TestResolvePalette(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		want  color.NRGBA
	}{
		{name: "cloud", input: "cloud", want: color.NRGBA{R: 255, G: 255, B: 255, A: 128}},
		{name: "case-insensitive grayscale", input: "GrAyScAlE", want: color.NRGBA{R: 128, G: 128, B: 128, A: 255}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			palette, err := resolvePalette(tt.input)
			if err != nil {
				t.Fatalf("resolvePalette(%q) error = %v", tt.input, err)
			}
			if got := palette(0.5); got != tt.want {
				t.Errorf("palette(0.5) = %#v, want %#v", got, tt.want)
			}
		})
	}
	if got, err := resolvePalette("unsupported"); err == nil || got != nil || !strings.Contains(err.Error(), "unsupported palette") {
		t.Errorf("resolvePalette(unsupported) = (%v, %v), want unsupported-palette error", got, err)
	}
}

func TestAxisAscending(t *testing.T) {
	tests := []struct {
		name     string
		values   []float64
		want     bool
		wantText string
	}{
		{name: "ascending", values: []float64{1, 2, 3}, want: true},
		{name: "descending", values: []float64{3, 2, 1}, want: false},
		{name: "too short", values: []float64{1}, wantText: "need at least two coordinates"},
		{name: "duplicate", values: []float64{1, 1}, wantText: "non-monotonic coordinate at index 1"},
		{name: "direction changes", values: []float64{1, 3, 2}, wantText: "non-monotonic coordinate at index 2"},
		{name: "nan", values: []float64{1, math.NaN()}, wantText: "non-finite coordinate at index 1"},
		{name: "positive infinity", values: []float64{math.Inf(1), 2}, wantText: "non-finite coordinate at index 0"},
		{name: "negative infinity", values: []float64{1, math.Inf(-1)}, wantText: "non-finite coordinate at index 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := axisAscending(tt.values)
			if tt.wantText != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantText) {
					t.Errorf("axisAscending() error = %v, want text %q", err, tt.wantText)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("axisAscending() = (%t, %v), want (%t, nil)", got, err, tt.want)
			}
		})
	}
}

func TestRasterOrientation(t *testing.T) {
	dataset, err := netcdf.Open(commandFixturePath(t, "render.nc"))
	if err != nil {
		t.Fatalf("netcdf.Open() error = %v", err)
	}
	defer dataset.Close()
	frame, err := dataset.ReadFrame("tcc", 0)
	if err != nil {
		t.Fatalf("ReadFrame() error = %v", err)
	}
	got, err := rasterOrientation(dataset, frame)
	if err != nil {
		t.Fatalf("rasterOrientation() error = %v", err)
	}
	if got != (rendering.RasterOptions{FlipX: true, FlipY: false}) {
		t.Errorf("orientation = %#v, want longitude flip only", got)
	}

	badDimensions := *frame
	badDimensions.Variable.Dimensions = badDimensions.Variable.Dimensions[:2]
	if _, err := rasterOrientation(dataset, &badDimensions); !errors.Is(err, netcdf.ErrInvalidFrameDimensions) {
		t.Errorf("rasterOrientation(invalid dimensions) error = %v, want ErrInvalidFrameDimensions", err)
	}
	wrongLength := *frame
	wrongLength.Height++
	if _, err := rasterOrientation(dataset, &wrongLength); err == nil || !strings.Contains(err.Error(), "length mismatch") {
		t.Errorf("rasterOrientation(length mismatch) error = %v, want coordinate length error", err)
	}
	missingCoordinate := *frame
	missingCoordinate.Variable.Dimensions = append([]netcdf.Dimension(nil), frame.Variable.Dimensions...)
	missingCoordinate.Variable.Dimensions[1].Name = "missing_latitude"
	if _, err := rasterOrientation(dataset, &missingCoordinate); err == nil || !strings.Contains(err.Error(), "read \"missing_latitude\"") {
		t.Errorf("rasterOrientation(missing coordinate) error = %v, want wrapped coordinate read error", err)
	}
}

func TestRenderFrame(t *testing.T) {
	fixture := commandFixturePath(t, "render.nc")
	t.Run("encodes a valid cloud frame", func(t *testing.T) {
		frame, data, err := renderFrame(context.Background(), renderOptions{Input: fixture, Variable: "tcc", Palette: "cloud"})
		if err != nil {
			t.Fatalf("renderFrame() error = %v", err)
		}
		if frame.Width != 3 || frame.Height != 2 || len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
			t.Errorf("rendered frame = (%dx%d, %d bytes, %q), want a 3x2 WebP", frame.Width, frame.Height, len(data), data[:min(len(data), 12)])
		}
	})

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if frame, data, err := renderFrame(canceled, renderOptions{Input: fixture, Variable: "tcc", Palette: "cloud"}); !errors.Is(err, context.Canceled) || frame != nil || data != nil {
		t.Errorf("renderFrame(canceled) = (%v, %d bytes, %v), want context cancellation and nil results", frame, len(data), err)
	}
	if _, _, err := renderFrame(context.Background(), renderOptions{Input: fixture, Variable: "tcc", Palette: "unsupported"}); err == nil || !strings.Contains(err.Error(), "unsupported palette") {
		t.Errorf("renderFrame(unsupported palette) error = %v, want palette error", err)
	}
	if _, _, err := renderFrame(context.Background(), renderOptions{Input: filepath.Join(t.TempDir(), "missing.nc"), Variable: "tcc", Palette: "cloud"}); err == nil {
		t.Error("renderFrame(missing input) error = nil, want open error")
	}
	if _, _, err := renderFrame(context.Background(), renderOptions{Input: fixture, Variable: "missing", Palette: "cloud"}); err == nil || !strings.Contains(err.Error(), "decode frame") {
		t.Errorf("renderFrame(missing variable) error = %v, want wrapped decode error", err)
	}
	if _, _, err := renderFrame(context.Background(), renderOptions{Input: commandFixturePath(t, "frames.nc"), Variable: "temperature", Palette: "cloud"}); err == nil || !strings.Contains(err.Error(), "requires units 0-1") {
		t.Errorf("renderFrame(invalid cloud units) error = %v, want units validation error", err)
	}
}

func TestRunRenderValidationAndOutput(t *testing.T) {
	base := prepareCommandTest(t)
	fixture := commandFixturePath(t, "render.nc")
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{name: "missing input", args: []string{"render", "--output", "out.webp"}, want: "--input is required"},
		{name: "missing output", args: []string{"render", "--input", fixture}, want: "--output is required"},
		{name: "wrong output extension", args: []string{"render", "--input", fixture, "--output", "out.png"}, want: ".webp extension"},
		{name: "negative index", args: []string{"render", "--input", fixture, "--output", "out.webp", "--time-index=-1"}, want: "time index must not be negative"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := executeForecastCommand(t, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("render error = %v, want text %q", err, tt.want)
			}
		})
	}

	outputPath := filepath.Join(base, "nested", "rendered.WEBP")
	stdout, stderr, err := executeForecastCommand(t, "render", "--input", fixture, "--output", outputPath, "--variable", "tcc", "--palette", "grayscale")
	if err != nil {
		t.Fatalf("render success command error = %v; stderr=%q", err, stderr)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("ReadFile(output) error = %v", err)
	}
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" || !strings.Contains(stdout, "Variable:    tcc") || !strings.Contains(stdout, outputPath) {
		t.Errorf("render result output=%q, file bytes=%d; want WebP and summary", stdout, len(data))
	}

	if err := os.Mkdir(filepath.Join(base, "occupied.webp"), 0o755); err != nil {
		t.Fatalf("Mkdir(occupied.webp) error = %v", err)
	}
	_, _, err = executeForecastCommand(t, "render", "--input", fixture, "--output", filepath.Join(base, "occupied.webp"), "--variable", "tcc")
	if err == nil || !strings.Contains(err.Error(), "write output") {
		t.Errorf("render existing output error = %v, want wrapped no-overwrite error", err)
	}

	wantErr := errors.New("summary unavailable")
	cmd := newRootCommand()
	cmd.SetArgs([]string{"render", "--input", fixture, "--output", filepath.Join(base, "summary-error.webp"), "--variable", "tcc"})
	cmd.SetOut(testErrorWriter{err: wantErr})
	if err := cmd.Execute(); !errors.Is(err, wantErr) {
		t.Errorf("render summary write error = %v, want writer error", err)
	}
}

func TestWriteRenderedImageErrors(t *testing.T) {
	base := t.TempDir()
	parentFile := filepath.Join(base, "file")
	if err := os.WriteFile(parentFile, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("WriteFile(parent) error = %v", err)
	}
	if err := writeRenderedImage(filepath.Join(parentFile, "image.webp"), []byte("webp")); err == nil {
		t.Error("writeRenderedImage() with non-directory parent returned nil error")
	}
	if err := writeRenderedImage(filepath.Join(base, "image.bin"), []byte("image")); err != nil {
		t.Fatalf("writeRenderedImage() error = %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(base, "image.bin")); err != nil || string(got) != "image" {
		t.Errorf("written file = (%q, %v), want image contents", got, err)
	}
}
