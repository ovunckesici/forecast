package tile

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"sync"
	"testing"
)

func newPyramidTestGenerator(t *testing.T, sample func(float64, float64) (float32, bool)) *Generator {
	t.Helper()
	generator, err := NewGenerator(
		samplerFunc(sample),
		func(float32) color.NRGBA { return color.NRGBA{R: 30, G: 90, B: 150, A: 255} },
		DefaultTileSize,
	)
	if err != nil {
		t.Fatalf("NewGenerator() error = %v", err)
	}
	return generator
}

func fullPyramidTestBounds() Bounds {
	return Bounds{West: -180, East: 180, South: -MaxMercatorLatitude, North: MaxMercatorLatitude}
}

func TestNewPyramid(t *testing.T) {
	generator := newPyramidTestGenerator(t, func(float64, float64) (float32, bool) { return 1, true })
	for _, tt := range []struct {
		name      string
		generator *Generator
		options   PyramidOptions
		wantErr   string
	}{
		{name: "valid", generator: generator, options: PyramidOptions{MinZoom: 0, MaxZoom: 2, Workers: 4}},
		{name: "nil generator", options: PyramidOptions{Workers: 1}, wantErr: "tile generator is required"},
		{name: "zero workers", generator: generator, options: PyramidOptions{Workers: 0}, wantErr: "invalid worker count: 0"},
		{name: "negative workers", generator: generator, options: PyramidOptions{Workers: -1}, wantErr: "invalid worker count: -1"},
		{name: "too many workers", generator: generator, options: PyramidOptions{Workers: 257}, wantErr: "invalid worker count: 257"},
		{name: "negative minimum zoom", generator: generator, options: PyramidOptions{MinZoom: -1, MaxZoom: 0, Workers: 1}, wantErr: ErrInvalidZoomRange.Error()},
		{name: "maximum above limit", generator: generator, options: PyramidOptions{MinZoom: 0, MaxZoom: MaxZoom + 1, Workers: 1}, wantErr: ErrInvalidZoomRange.Error()},
		{name: "minimum above maximum", generator: generator, options: PyramidOptions{MinZoom: 2, MaxZoom: 1, Workers: 1}, wantErr: ErrInvalidZoomRange.Error()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewPyramid(tt.generator, tt.options)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("NewPyramid() error = %v, want text %q", err, tt.wantErr)
				}
				if got != nil {
					t.Errorf("NewPyramid() = %#v, want nil on error", got)
				}
				return
			}
			if err != nil || got == nil {
				t.Fatalf("NewPyramid() = (%v, %v), want a pyramid", got, err)
			}
			if got.options != tt.options || got.generator != tt.generator {
				t.Errorf("pyramid fields = (%#v, %p), want (%#v, %p)", got.options, got.generator, tt.options, tt.generator)
			}
		})
	}
}

func TestPyramidGenerateWritesUniqueTilesAndCountsBytes(t *testing.T) {
	pyramid, err := NewPyramid(
		newPyramidTestGenerator(t, func(longitude, _ float64) (float32, bool) { return 0.5, longitude >= 0 }),
		PyramidOptions{MinZoom: 0, MaxZoom: 1, Workers: 4},
	)
	if err != nil {
		t.Fatalf("NewPyramid() error = %v", err)
	}
	var mu sync.Mutex
	written := make(map[XYZ][]byte)
	writer := writerFunc(func(_ context.Context, encoded EncodedTile) error {
		mu.Lock()
		defer mu.Unlock()
		if _, exists := written[encoded.XYZ]; exists {
			return errors.New("duplicate tile delivery")
		}
		written[encoded.XYZ] = append([]byte(nil), encoded.Data...)
		return nil
	})
	stats, err := pyramid.Generate(context.Background(), fullPyramidTestBounds(), writer)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if stats.Candidates != 5 || stats.Written != 3 || stats.Skipped != 2 {
		t.Errorf("Generate() stats = %#v, want candidates=5 written=3 skipped=2", stats)
	}
	wantTiles := map[XYZ]bool{
		{Z: 0, X: 0, Y: 0}: true,
		{Z: 1, X: 1, Y: 0}: true,
		{Z: 1, X: 1, Y: 1}: true,
	}
	if len(written) != len(wantTiles) {
		t.Fatalf("writer received %d tiles, want %d: %#v", len(written), len(wantTiles), written)
	}
	var byteCount int64
	for xyz, data := range written {
		if !wantTiles[xyz] {
			t.Errorf("unexpected tile delivered: %v", xyz)
		}
		if len(data) < 16 || string(data[:4]) != "RIFF" || string(data[8:16]) != "WEBPVP8L" {
			t.Errorf("tile %v is not a lossless WebP: %q", xyz, data[:min(16, len(data))])
		}
		byteCount += int64(len(data))
	}
	if stats.Bytes != byteCount {
		t.Errorf("stats.Bytes = %d, want sum of written tile bytes %d", stats.Bytes, byteCount)
	}
	if stats.Duration < 0 {
		t.Errorf("stats.Duration = %s, want non-negative duration", stats.Duration)
	}
}

func TestPyramidGenerateSkipsEmptyTiles(t *testing.T) {
	pyramid, err := NewPyramid(
		newPyramidTestGenerator(t, func(float64, float64) (float32, bool) { return 0, false }),
		PyramidOptions{Workers: 2},
	)
	if err != nil {
		t.Fatalf("NewPyramid() error = %v", err)
	}
	writes := 0
	stats, err := pyramid.Generate(context.Background(), fullPyramidTestBounds(), writerFunc(func(context.Context, EncodedTile) error {
		writes++
		return nil
	}))
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if stats.Candidates != 1 || stats.Written != 0 || stats.Skipped != 1 || stats.Bytes != 0 || writes != 0 {
		t.Errorf("empty Generate() = (stats=%#v, writes=%d), want one skipped candidate and no write", stats, writes)
	}
}

func TestPyramidGenerateValidationAndErrors(t *testing.T) {
	pyramid, err := NewPyramid(
		newPyramidTestGenerator(t, func(float64, float64) (float32, bool) { return 1, true }),
		PyramidOptions{Workers: 1},
	)
	if err != nil {
		t.Fatalf("NewPyramid() error = %v", err)
	}
	if stats, err := pyramid.Generate(context.Background(), fullPyramidTestBounds(), nil); err == nil || stats != (PyramidStats{}) {
		t.Errorf("Generate() with nil writer = (%#v, %v), want zero stats and error", stats, err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if stats, err := pyramid.Generate(canceled, fullPyramidTestBounds(), writerFunc(func(context.Context, EncodedTile) error { return nil })); !errors.Is(err, context.Canceled) || stats != (PyramidStats{}) {
		t.Errorf("Generate() with canceled parent = (%#v, %v), want zero stats and context.Canceled", stats, err)
	}
	if stats, err := pyramid.Generate(context.Background(), Bounds{West: 5, East: -5, South: -2, North: 2}, writerFunc(func(context.Context, EncodedTile) error { return nil })); !errors.Is(err, ErrInvalidBounds) || stats != (PyramidStats{}) {
		t.Errorf("Generate() with invalid bounds = (%#v, %v), want zero stats and ErrInvalidBounds", stats, err)
	}
	wantErr := errors.New("disk full")
	stats, err := pyramid.Generate(context.Background(), fullPyramidTestBounds(), writerFunc(func(context.Context, EncodedTile) error { return wantErr }))
	if !errors.Is(err, wantErr) || !strings.Contains(err.Error(), "write tile 0/0/0") {
		t.Errorf("Generate() writer failure = %v, want wrapped disk error", err)
	}
	if stats.Candidates != 1 || stats.Written != 0 || stats.Skipped != 0 || stats.Bytes != 0 {
		t.Errorf("failed write stats = %#v, want one candidate and no completed work", stats)
	}
}

func TestPyramidGenerateCancellationDuringSampling(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	pyramid, err := NewPyramid(
		newPyramidTestGenerator(t, func(float64, float64) (float32, bool) {
			calls++
			if calls == 1 {
				cancel()
			}
			return 1, true
		}),
		PyramidOptions{Workers: 1},
	)
	if err != nil {
		t.Fatalf("NewPyramid() error = %v", err)
	}
	writes := 0
	stats, err := pyramid.Generate(ctx, fullPyramidTestBounds(), writerFunc(func(context.Context, EncodedTile) error {
		writes++
		return nil
	}))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Generate() error = %v, want context.Canceled", err)
	}
	if stats.Candidates != 1 || stats.Written != 0 || stats.Skipped != 0 || writes != 0 {
		t.Errorf("canceled Generate() = (stats=%#v, writes=%d), want incomplete candidate and no write", stats, writes)
	}
	if calls == 0 || calls > DefaultTileSize {
		t.Errorf("sampler calls = %d, want cancellation during the first row", calls)
	}
}

func TestPyramidProcessTile(t *testing.T) {
	for _, tt := range []struct {
		name     string
		sample   func(float64, float64) (float32, bool)
		wantSkip bool
	}{
		{name: "nonempty", sample: func(float64, float64) (float32, bool) { return 1, true }},
		{name: "empty", sample: func(float64, float64) (float32, bool) { return 0, false }, wantSkip: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pyramid, err := NewPyramid(newPyramidTestGenerator(t, tt.sample), PyramidOptions{Workers: 1})
			if err != nil {
				t.Fatalf("NewPyramid() error = %v", err)
			}
			result, err := pyramid.processTile(context.Background(), XYZ{})
			if err != nil {
				t.Fatalf("processTile() error = %v", err)
			}
			if result.skipped != tt.wantSkip {
				t.Errorf("processTile() skipped = %v, want %v", result.skipped, tt.wantSkip)
			}
			if !tt.wantSkip && (result.tile.XYZ != (XYZ{}) || len(result.tile.Data) == 0) {
				t.Errorf("processTile() tile = %#v, want encoded z0 tile", result.tile)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pyramid, err := NewPyramid(newPyramidTestGenerator(t, func(float64, float64) (float32, bool) { return 1, true }), PyramidOptions{Workers: 1})
	if err != nil {
		t.Fatalf("NewPyramid() error = %v", err)
	}
	if result, err := pyramid.processTile(ctx, XYZ{}); !errors.Is(err, context.Canceled) || result.skipped || result.tile.XYZ != (XYZ{}) || len(result.tile.Data) != 0 {
		t.Errorf("processTile() canceled = (%#v, %v), want zero result and context.Canceled", result, err)
	}
	if result, err := pyramid.processTile(context.Background(), XYZ{X: 1}); !errors.Is(err, ErrInvalidX) || result.skipped || result.tile.XYZ != (XYZ{}) || len(result.tile.Data) != 0 {
		t.Errorf("processTile() invalid XYZ = (%#v, %v), want zero result and ErrInvalidX", result, err)
	}
}

func TestProduceTileJobsCancellationAndWorkerError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	jobs := make(chan XYZ)
	produceTileJobs(ctx, []TileRange{{Zoom: 0, MinX: 0, MaxX: 0, MinY: 0, MaxY: 0}}, jobs)
	if xyz, ok := <-jobs; ok {
		t.Errorf("produceTileJobs() sent %v after cancellation", xyz)
	}

	pyramid, err := NewPyramid(
		newPyramidTestGenerator(t, func(float64, float64) (float32, bool) { return 1, true }),
		PyramidOptions{Workers: 1},
	)
	if err != nil {
		t.Fatalf("NewPyramid() error = %v", err)
	}
	workerJobs := make(chan XYZ, 1)
	workerJobs <- XYZ{X: 1}
	close(workerJobs)
	results := make(chan pyramidResult, 1)
	err = pyramid.worker(context.Background(), workerJobs, results)
	if !errors.Is(err, ErrInvalidX) || !strings.Contains(err.Error(), "generate tile 0/1/0") {
		t.Errorf("worker() error = %v, want wrapped ErrInvalidX for the invalid job", err)
	}
	if len(results) != 0 {
		t.Errorf("worker() published %d results for an invalid job, want none", len(results))
	}
}
