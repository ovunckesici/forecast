package tile

import (
	"errors"
	"testing"
)

func TestTileRange(t *testing.T) {
	r := TileRange{Zoom: 3, MinX: 2, MaxX: 4, MinY: 1, MaxY: 2}
	if got := r.Width(); got != 3 {
		t.Errorf("Width() = %d, want 3", got)
	}
	if got := r.Height(); got != 2 {
		t.Errorf("Height() = %d, want 2", got)
	}
	if got := r.Count(); got != 6 {
		t.Errorf("Count() = %d, want 6", got)
	}
	for _, tt := range []struct {
		xyz  XYZ
		want bool
	}{
		{xyz: XYZ{Z: 3, X: 2, Y: 1}, want: true},
		{xyz: XYZ{Z: 3, X: 4, Y: 2}, want: true},
		{xyz: XYZ{Z: 3, X: 1, Y: 1}},
		{xyz: XYZ{Z: 3, X: 2, Y: 3}},
		{xyz: XYZ{Z: 2, X: 2, Y: 1}},
	} {
		if got := r.Contains(tt.xyz); got != tt.want {
			t.Errorf("Contains(%v) = %v, want %v", tt.xyz, got, tt.want)
		}
	}
}

func TestCalculateCoverage(t *testing.T) {
	tests := []struct {
		name    string
		bounds  Bounds
		zoom    int
		want    TileRange
		wantErr error
	}{
		{
			name:   "whole mercator world at zoom zero",
			bounds: Bounds{West: -180, East: 180, South: -MaxMercatorLatitude, North: MaxMercatorLatitude},
			zoom:   0,
			want:   TileRange{Zoom: 0, MinX: 0, MaxX: 0, MinY: 0, MaxY: 0},
		},
		{
			name:   "world at zoom two",
			bounds: Bounds{West: -180, East: 180, South: -MaxMercatorLatitude, North: MaxMercatorLatitude},
			zoom:   2,
			want:   TileRange{Zoom: 2, MinX: 0, MaxX: 3, MinY: 0, MaxY: 3},
		},
		{
			name:   "aligned east and south edges are exclusive",
			bounds: Bounds{West: -90, East: 0, South: 0, North: 10},
			zoom:   2,
			want:   TileRange{Zoom: 2, MinX: 1, MaxX: 1, MinY: 1, MaxY: 1},
		},
		{
			name:   "narrow bounds remain within one tile",
			bounds: Bounds{West: 1, East: 2, South: 1, North: 2},
			zoom:   3,
			want:   TileRange{Zoom: 3, MinX: 4, MaxX: 4, MinY: 3, MaxY: 3},
		},
		{
			name:   "mercator clips geographic polar bounds",
			bounds: Bounds{West: -180, East: 180, South: -90, North: 90},
			zoom:   1,
			want:   TileRange{Zoom: 1, MinX: 0, MaxX: 1, MinY: 0, MaxY: 1},
		},
		{name: "invalid bounds", bounds: Bounds{West: 10, East: -10, South: -5, North: 5}, zoom: 1, wantErr: ErrInvalidBounds},
		{name: "negative zoom", bounds: Bounds{West: -10, East: 10, South: -5, North: 5}, zoom: -1, wantErr: ErrInvalidZoom},
		{name: "zoom above maximum", bounds: Bounds{West: -10, East: 10, South: -5, North: 5}, zoom: MaxZoom + 1, wantErr: ErrInvalidZoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculateCoverage(tt.bounds, tt.zoom)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("CalculateCoverage() error = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Errorf("CalculateCoverage() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestCalculatePyramidCoverageAndCountTiles(t *testing.T) {
	bounds := Bounds{West: -10, East: 10, South: -10, North: 10}
	ranges, err := CalculatePyramidCoverage(bounds, 0, 2)
	if err != nil {
		t.Fatalf("CalculatePyramidCoverage() error = %v", err)
	}
	want := []TileRange{
		{Zoom: 0, MinX: 0, MaxX: 0, MinY: 0, MaxY: 0},
		{Zoom: 1, MinX: 0, MaxX: 1, MinY: 0, MaxY: 1},
		{Zoom: 2, MinX: 1, MaxX: 2, MinY: 1, MaxY: 2},
	}
	if len(ranges) != len(want) {
		t.Fatalf("CalculatePyramidCoverage() returned %d ranges, want %d", len(ranges), len(want))
	}
	for i := range want {
		if ranges[i] != want[i] {
			t.Errorf("range[%d] = %#v, want %#v", i, ranges[i], want[i])
		}
	}
	if got := CountTiles(ranges); got != 9 {
		t.Errorf("CountTiles() = %d, want 9", got)
	}
	maxZoomRange, err := CalculatePyramidCoverage(
		Bounds{West: -180, East: 180, South: -MaxMercatorLatitude, North: MaxMercatorLatitude},
		MaxZoom,
		MaxZoom,
	)
	if err != nil {
		t.Fatalf("CalculatePyramidCoverage() at MaxZoom error = %v", err)
	}
	if got, want := CountTiles(maxZoomRange), int64(1)<<(2*MaxZoom); got != want {
		t.Errorf("MaxZoom tile count = %d, want %d", got, want)
	}
}

func TestCalculatePyramidCoverageErrors(t *testing.T) {
	validBounds := Bounds{West: -10, East: 10, South: -5, North: 5}
	for _, tt := range []struct {
		name             string
		bounds           Bounds
		minZoom, maxZoom int
		wantErr          error
	}{
		{name: "negative minimum", bounds: validBounds, minZoom: -1, maxZoom: 2, wantErr: ErrInvalidZoomRange},
		{name: "maximum below minimum", bounds: validBounds, minZoom: 2, maxZoom: 1, wantErr: ErrInvalidZoomRange},
		{name: "maximum above limit", bounds: validBounds, minZoom: 0, maxZoom: MaxZoom + 1, wantErr: ErrInvalidZoomRange},
		{name: "invalid bounds wrapped", bounds: Bounds{West: 10, East: -10, South: -5, North: 5}, minZoom: 0, maxZoom: 1, wantErr: ErrInvalidBounds},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculatePyramidCoverage(tt.bounds, tt.minZoom, tt.maxZoom)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("CalculatePyramidCoverage() error = %v, want %v", err, tt.wantErr)
			}
			if got != nil {
				t.Errorf("CalculatePyramidCoverage() = %#v, want nil on error", got)
			}
		})
	}
}

func TestCountTilesEmptySingleZoomAndAllZooms(t *testing.T) {
	if got := CountTiles(nil); got != 0 {
		t.Errorf("CountTiles(nil) = %d, want 0", got)
	}

	world := Bounds{
		West:  -180,
		East:  180,
		South: -MaxMercatorLatitude,
		North: MaxMercatorLatitude,
	}
	singleZoom, err := CalculatePyramidCoverage(world, 2, 2)
	if err != nil {
		t.Fatalf("CalculatePyramidCoverage() for one zoom error = %v", err)
	}
	if got := CountTiles(singleZoom); got != 16 {
		t.Errorf("CountTiles() for zoom 2 = %d, want 16", got)
	}

	allZooms, err := CalculatePyramidCoverage(world, 0, 2)
	if err != nil {
		t.Fatalf("CalculatePyramidCoverage() for all zooms error = %v", err)
	}
	if got := CountTiles(allZooms); got != 21 {
		t.Errorf("CountTiles() for zooms 0 through 2 = %d, want 21", got)
	}
}
