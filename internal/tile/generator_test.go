package tile

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"testing"

	"forecast/internal/rendering"
)

type samplerFunc func(longitude, latitude float64) (float32, bool)

func (f samplerFunc) Sample(longitude, latitude float64) (float32, bool) {
	return f(longitude, latitude)
}

func TestNewGenerator(t *testing.T) {
	sampler := samplerFunc(func(float64, float64) (float32, bool) { return 1, true })
	palette := rendering.Palette(func(float32) color.NRGBA { return color.NRGBA{A: 255} })
	for _, tt := range []struct {
		name    string
		sampler Sampler
		palette rendering.Palette
		size    int
		wantErr string
	}{
		{name: "valid 256", sampler: sampler, palette: palette, size: 256},
		{name: "valid 512", sampler: sampler, palette: palette, size: 512},
		{name: "nil sampler", palette: palette, size: 256, wantErr: "sampler is required"},
		{name: "nil palette", sampler: sampler, size: 256, wantErr: "palette is required"},
		{name: "unsupported size", sampler: sampler, palette: palette, size: 128, wantErr: "unsupported tile size 128"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewGenerator(tt.sampler, tt.palette, tt.size)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("NewGenerator() error = %v, want %q", err, tt.wantErr)
				}
				if got != nil {
					t.Errorf("NewGenerator() = %#v, want nil on error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewGenerator() error = %v", err)
			}
			if got == nil || got.size != tt.size {
				t.Errorf("NewGenerator() = %#v, want generator size %d", got, tt.size)
			}
		})
	}
}

func TestPixelCoordinates(t *testing.T) {
	longitudes, latitudes := pixelCoordinates(XYZ{X: 0, Y: 0, Z: 1}, 2)
	wantLongitudes := []float64{-135, -45}
	wantLatitudes := []float64{79.17133464081945, 40.97989806962013}
	if len(longitudes) != len(wantLongitudes) || len(latitudes) != len(wantLatitudes) {
		t.Fatalf("pixelCoordinates() lengths = (%d,%d), want (%d,%d)", len(longitudes), len(latitudes), len(wantLongitudes), len(wantLatitudes))
	}
	for i := range wantLongitudes {
		if math.Abs(longitudes[i]-wantLongitudes[i]) > 1e-12 {
			t.Errorf("longitude[%d] = %.12f, want %.12f", i, longitudes[i], wantLongitudes[i])
		}
		if math.Abs(latitudes[i]-wantLatitudes[i]) > 1e-9 {
			t.Errorf("latitude[%d] = %.12f, want %.12f", i, latitudes[i], wantLatitudes[i])
		}
	}
}

func TestGeneratorGenerate(t *testing.T) {
	const size = DefaultTileSize
	var calls int
	var firstLongitude, firstLatitude float64
	generator, err := NewGenerator(
		samplerFunc(func(longitude, latitude float64) (float32, bool) {
			calls++
			if calls == 1 {
				firstLongitude, firstLatitude = longitude, latitude
			}
			return 42, true
		}),
		func(float32) color.NRGBA { return color.NRGBA{R: 42, G: 10, B: 20, A: 255} },
		size,
	)
	if err != nil {
		t.Fatalf("NewGenerator() error = %v", err)
	}
	xyz := XYZ{X: 0, Y: 0, Z: 1}
	result, err := generator.Generate(context.Background(), xyz)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if result.XYZ != xyz || result.Image == nil || result.Image.Rect != image.Rect(0, 0, size, size) {
		t.Fatalf("Generate() result metadata = (xyz=%v, image=%v), want tile %v and %dx%d image", result.XYZ, result.Image, xyz, size, size)
	}
	if calls != size*size || result.ValidPixels != size*size || result.Empty() {
		t.Errorf("Generate() calls/valid/empty = %d/%d/%v, want %d/%d/false", calls, result.ValidPixels, result.Empty(), size*size, size*size)
	}
	if math.Abs(firstLongitude-(-179.6484375)) > 1e-12 || math.Abs(firstLatitude-85.0207077431) > 1e-8 {
		t.Errorf("first sample coordinate = (%g,%g), want tile's first pixel center", firstLongitude, firstLatitude)
	}
	if got := result.Image.NRGBAAt(0, 0); got != (color.NRGBA{R: 42, G: 10, B: 20, A: 255}) {
		t.Errorf("first pixel = %#v, want palette color", got)
	}
}

func TestGeneratorGenerateEmpty(t *testing.T) {
	palletCalls := 0
	generator, err := NewGenerator(
		samplerFunc(func(float64, float64) (float32, bool) { return 0, false }),
		func(float32) color.NRGBA {
			palletCalls++
			return color.NRGBA{A: 255}
		},
		DefaultTileSize,
	)
	if err != nil {
		t.Fatalf("NewGenerator() error = %v", err)
	}
	result, err := generator.Generate(context.Background(), XYZ{})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if !result.Empty() || result.ValidPixels != 0 || result.Image == nil {
		t.Errorf("empty result = (empty=%v valid=%d image nil=%v), want empty image", result.Empty(), result.ValidPixels, result.Image == nil)
	}
	if palletCalls != 0 || result.Image.NRGBAAt(0, 0) != (color.NRGBA{}) {
		t.Errorf("invalid sample changed output: palette calls=%d first pixel=%#v", palletCalls, result.Image.NRGBAAt(0, 0))
	}
}

func TestGeneratorGenerateCancellationAndValidation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var calls int
	generator, err := NewGenerator(
		samplerFunc(func(float64, float64) (float32, bool) {
			calls++
			if calls == 1 {
				cancel()
			}
			return 1, true
		}),
		func(float32) color.NRGBA { return color.NRGBA{A: 255} },
		DefaultTileSize,
	)
	if err != nil {
		t.Fatalf("NewGenerator() error = %v", err)
	}
	if result, err := generator.Generate(ctx, XYZ{}); !errors.Is(err, context.Canceled) || result != (Result{}) {
		t.Errorf("Generate() after in-loop cancellation = (%#v,%v), want zero result and context.Canceled", result, err)
	}
	if calls != DefaultTileSize {
		t.Errorf("sampler calls after cancellation = %d, want one row (%d) before context check", calls, DefaultTileSize)
	}

	preCanceled, stop := context.WithCancel(context.Background())
	stop()
	calls = 0
	if result, err := generator.Generate(preCanceled, XYZ{}); !errors.Is(err, context.Canceled) || result != (Result{}) || calls != 0 {
		t.Errorf("Generate() with pre-canceled context = (%#v,%v), sampler calls=%d", result, err, calls)
	}
	if result, err := generator.Generate(context.Background(), XYZ{X: 1, Z: 0}); !errors.Is(err, ErrInvalidX) || result != (Result{}) || calls != 0 {
		t.Errorf("Generate() with invalid XYZ = (%#v,%v), sampler calls=%d", result, err, calls)
	}
}

type vertexField struct{}

func (vertexField) Sample(lon, lat float64) (float32, bool) {
	if lon < 0 {
		return 0, false
	}
	return float32((lon + 90 - lat) / 360), true
}

func TestDataVertices(t *testing.T) {
	g, err := NewDataGenerator(vertexField{})
	if err != nil {
		t.Fatal(err)
	}
	get := func(x, y int) *image.NRGBA {
		r, err := g.Generate(t.Context(), XYZ{Z: 2, X: x, Y: y})
		if err != nil {
			t.Fatal(err)
		}
		if r.Image.Rect.Dx() != 257 {
			t.Fatal(r.Image.Rect)
		}
		return r.Image
	}
	a, b, c := get(2, 1), get(3, 1), get(2, 2)
	for i := range 257 {
		if a.NRGBAAt(256, i) != b.NRGBAAt(0, i) || a.NRGBAAt(i, 256) != c.NRGBAAt(i, 0) {
			t.Fatal("seam at", i)
		}
	}
	if a.NRGBAAt(0, 256) != (color.NRGBA{R: 64, A: 255}) || get(1, 1).NRGBAAt(0, 0).A != 0 {
		t.Fatal("incorrect vertex or mask")
	}
}
