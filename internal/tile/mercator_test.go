package tile

import (
	"errors"
	"math"
	"testing"
)

func requireNear(t *testing.T, got, want, tolerance float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tolerance {
		t.Errorf("got %.12f, want %.12f (tolerance %.3g)", got, want, tolerance)
	}
}

func TestWorldCoordinateConversions(t *testing.T) {
	for _, tt := range []struct {
		longitude float64
		worldX    float64
	}{
		{longitude: -180, worldX: 0},
		{longitude: 0, worldX: 0.5},
		{longitude: 180, worldX: 1},
	} {
		if got := LongitudeToWorldX(tt.longitude); got != tt.worldX {
			t.Errorf("LongitudeToWorldX(%g) = %g, want %g", tt.longitude, got, tt.worldX)
		}
		if got := WorldXToLongitude(tt.worldX); got != tt.longitude {
			t.Errorf("WorldXToLongitude(%g) = %g, want %g", tt.worldX, got, tt.longitude)
		}
	}

	for _, tt := range []struct {
		latitude float64
		worldY   float64
	}{
		{latitude: MaxMercatorLatitude, worldY: 0},
		{latitude: 45, worldY: 0.35972503691520497},
		{latitude: 0, worldY: 0.5},
		{latitude: -45, worldY: 0.640274963084795},
		{latitude: -MaxMercatorLatitude, worldY: 1},
	} {
		requireNear(t, LatitudeToWorldY(tt.latitude), tt.worldY, 1e-12)
		requireNear(t, WorldYToLatitude(tt.worldY), tt.latitude, 1e-9)
	}
	if got := LatitudeToWorldY(90); math.Abs(got) > 1e-12 {
		t.Errorf("LatitudeToWorldY(90) = %g, want north-edge clamp near 0", got)
	}
	if got := LatitudeToWorldY(-90); math.Abs(got-1) > 1e-12 {
		t.Errorf("LatitudeToWorldY(-90) = %g, want south-edge clamp near 1", got)
	}
}

func TestFromLonLat(t *testing.T) {
	tests := []struct {
		name      string
		longitude float64
		latitude  float64
		zoom      int
		want      XYZ
		wantErr   error
	}{
		{name: "equator and prime meridian", longitude: 0, latitude: 0, zoom: 1, want: XYZ{X: 1, Y: 1, Z: 1}},
		{name: "north west corner", longitude: -180, latitude: 90, zoom: 2, want: XYZ{X: 0, Y: 0, Z: 2}},
		{name: "east edge clamps to last column", longitude: 180, latitude: 0, zoom: 2, want: XYZ{X: 3, Y: 2, Z: 2}},
		{name: "south edge clamps to last row", longitude: 0, latitude: -90, zoom: 2, want: XYZ{X: 2, Y: 3, Z: 2}},
		{name: "nan longitude", longitude: math.NaN(), latitude: 0, zoom: 1, wantErr: ErrInvalidCoordinate},
		{name: "infinite longitude", longitude: math.Inf(1), latitude: 0, zoom: 1, wantErr: ErrInvalidCoordinate},
		{name: "latitude outside range", longitude: 0, latitude: 91, zoom: 1, wantErr: ErrInvalidCoordinate},
		{name: "latitude nan", longitude: 0, latitude: math.NaN(), zoom: 1, wantErr: ErrInvalidCoordinate},
		{name: "negative zoom", longitude: 0, latitude: 0, zoom: -1, wantErr: ErrInvalidZoom},
		{name: "zoom beyond maximum", longitude: 0, latitude: 0, zoom: MaxZoom + 1, wantErr: ErrInvalidZoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FromLonLat(tt.longitude, tt.latitude, tt.zoom)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("FromLonLat(%g,%g,%d) error = %v, want %v", tt.longitude, tt.latitude, tt.zoom, err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Errorf("FromLonLat(%g,%g,%d) = %#v, want %#v", tt.longitude, tt.latitude, tt.zoom, got, tt.want)
			}
		})
	}
}

func TestXYZBounds(t *testing.T) {
	tests := []struct {
		name string
		tile XYZ
		want Bounds
	}{
		{name: "whole world", tile: XYZ{Z: 0}, want: Bounds{West: -180, East: 180, South: -MaxMercatorLatitude, North: MaxMercatorLatitude}},
		{name: "north west quadrant", tile: XYZ{X: 0, Y: 0, Z: 1}, want: Bounds{West: -180, East: 0, South: 0, North: MaxMercatorLatitude}},
		{name: "south east quadrant", tile: XYZ{X: 1, Y: 1, Z: 1}, want: Bounds{West: 0, East: 180, South: -MaxMercatorLatitude, North: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.tile.Bounds()
			if err != nil {
				t.Fatalf("Bounds() error = %v", err)
			}
			for field, pair := range map[string][2]float64{
				"west": {got.West, tt.want.West}, "east": {got.East, tt.want.East},
				"south": {got.South, tt.want.South}, "north": {got.North, tt.want.North},
			} {
				if math.Abs(pair[0]-pair[1]) > 1e-9 {
					t.Errorf("Bounds().%s = %.12f, want %.12f", field, pair[0], pair[1])
				}
			}
			if got.North <= got.South {
				t.Errorf("bounds latitude order is inverted: north=%g south=%g", got.North, got.South)
			}
		})
	}
	if got, err := (XYZ{X: 2, Y: 0, Z: 1}).Bounds(); !errors.Is(err, ErrInvalidX) || got != (Bounds{}) {
		t.Errorf("invalid tile Bounds() = (%#v,%v), want zero bounds and ErrInvalidX", got, err)
	}
}

func TestXYZPixelLonLat(t *testing.T) {
	tile := XYZ{Z: 0}
	longitude, latitude, err := tile.PixelLonLat(0, 0, 1)
	if err != nil {
		t.Fatalf("PixelLonLat() error = %v", err)
	}
	requireNear(t, longitude, 0, 1e-12)
	requireNear(t, latitude, 0, 1e-9)

	longitude, latitude, err = (XYZ{X: 0, Y: 0, Z: 1}).PixelLonLat(0, 0, 2)
	if err != nil {
		t.Fatalf("PixelLonLat() error = %v", err)
	}
	requireNear(t, longitude, -135, 1e-12)
	requireNear(t, latitude, 79.17133464081945, 1e-9)

	for _, tt := range []struct {
		name string
		tile XYZ
		px   int
		py   int
		size int
	}{
		{name: "zero size", tile: tile, px: 0, py: 0, size: 0},
		{name: "negative size", tile: tile, px: 0, py: 0, size: -1},
		{name: "negative pixel", tile: tile, px: -1, py: 0, size: 2},
		{name: "pixel at exclusive bound", tile: tile, px: 2, py: 0, size: 2},
		{name: "invalid tile takes precedence", tile: XYZ{X: 2, Z: 1}, px: -1, py: -1, size: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gotLon, gotLat, err := tt.tile.PixelLonLat(tt.px, tt.py, tt.size)
			if err == nil || gotLon != 0 || gotLat != 0 {
				t.Errorf("PixelLonLat() = (%g,%g,%v), want zero coordinates and error", gotLon, gotLat, err)
			}
		})
	}
}
