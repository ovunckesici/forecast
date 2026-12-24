package grid

import (
	"errors"
	"math"
	"testing"
)

func TestAxisStep(t *testing.T) {
	tests := []struct {
		name    string
		values  []float64
		want    float64
		wantErr error
	}{
		{name: "increasing", values: []float64{1, 2, 3}, want: 1},
		{name: "decreasing", values: []float64{4, 2, 0}, want: -2},
		{name: "tolerated rounding", values: []float64{0, 1, 2.000001}, want: 1.0000005},
		{name: "too few values", values: []float64{1}, wantErr: ErrInvalidGrid},
		{name: "duplicate axis", values: []float64{2, 2, 2}, wantErr: ErrIrregularAxis},
		{name: "irregular axis", values: []float64{0, 1.1, 2}, wantErr: ErrIrregularAxis},
		{name: "nan coordinate", values: []float64{0, math.NaN(), 2}, wantErr: ErrIrregularAxis},
		{name: "infinite coordinate", values: []float64{0, 1, math.Inf(1)}, wantErr: ErrIrregularAxis},
		{name: "infinite step", values: []float64{math.Inf(-1), 0}, wantErr: ErrIrregularAxis},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := axisStep(tt.values)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("axisStep(%v) error = %v, want %v", tt.values, err, tt.wantErr)
			}
			if err == nil && math.Abs(got-tt.want) > 1e-12 {
				t.Errorf("axisStep(%v) = %.12g, want %.12g", tt.values, got, tt.want)
			}
		})
	}
}

func TestNewRegularGrid(t *testing.T) {
	tests := []struct {
		name       string
		longitudes []float64
		latitudes  []float64
		values     []float32
		wantErr    error
	}{
		{
			name:       "valid ascending coordinates",
			longitudes: []float64{10, 12, 14},
			latitudes:  []float64{-2, 0},
			values:     []float32{1, 2, 3, 4, 5, 6},
		},
		{
			name:       "valid descending coordinates",
			longitudes: []float64{14, 12, 10},
			latitudes:  []float64{2, 0},
			values:     []float32{1, 2, 3, 4, 5, 6},
		},
		{name: "too few longitudes", longitudes: []float64{1}, latitudes: []float64{1, 2}, values: []float32{1, 2}, wantErr: ErrInvalidGrid},
		{name: "too few latitudes", longitudes: []float64{1, 2}, latitudes: []float64{1}, values: []float32{1, 2}, wantErr: ErrInvalidGrid},
		{name: "incorrect value count", longitudes: []float64{1, 2}, latitudes: []float64{1, 2}, values: []float32{1, 2, 3}, wantErr: ErrInvalidGrid},
		{name: "irregular longitude", longitudes: []float64{0, 1, 3}, latitudes: []float64{0, 1}, values: make([]float32, 6), wantErr: ErrIrregularAxis},
		{name: "irregular latitude", longitudes: []float64{0, 1}, latitudes: []float64{0, 1, 3}, values: make([]float32, 6), wantErr: ErrIrregularAxis},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewRegularGrid(tt.longitudes, tt.latitudes, tt.values)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewRegularGrid() error = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				if got != nil {
					t.Errorf("NewRegularGrid() grid = %#v, want nil on error", got)
				}
				return
			}
			if got.width != len(tt.longitudes) || got.height != len(tt.latitudes) || got.originX != tt.longitudes[0] || got.originY != tt.latitudes[0] {
				t.Errorf("grid metadata = %#v, want dimensions %dx%d and origin (%g,%g)", got, len(tt.longitudes), len(tt.latitudes), tt.longitudes[0], tt.latitudes[0])
			}
			if len(got.values) != len(tt.values) {
				t.Errorf("grid values length = %d, want %d", len(got.values), len(tt.values))
			}
		})
	}
}

func TestRegularGridGridPosition(t *testing.T) {
	grid, err := NewRegularGrid(
		[]float64{10, 12, 14},
		[]float64{4, 2, 0},
		make([]float32, 9),
	)
	if err != nil {
		t.Fatalf("NewRegularGrid() error = %v", err)
	}

	tests := []struct {
		name       string
		longitude  float64
		latitude   float64
		wantX      float64
		wantY      float64
		wantInside bool
	}{
		{name: "origin", longitude: 10, latitude: 4, wantX: 0, wantY: 0, wantInside: true},
		{name: "fractional descending axes", longitude: 13, latitude: 3, wantX: 1.5, wantY: 0.5, wantInside: true},
		{name: "last coordinate", longitude: 14, latitude: 0, wantX: 2, wantY: 2, wantInside: true},
		{name: "clamp near lower edge", longitude: 10 - 1e-10, latitude: 4, wantX: 0, wantY: 0, wantInside: true},
		{name: "clamp near upper edge", longitude: 14 + 1e-10, latitude: 0, wantX: 2, wantY: 2, wantInside: true},
		{name: "outside longitude", longitude: 9.999, latitude: 2, wantInside: false},
		{name: "outside latitude", longitude: 12, latitude: -0.001, wantInside: false},
		{name: "nan longitude", longitude: math.NaN(), latitude: 2, wantInside: false},
		{name: "infinite latitude", longitude: 12, latitude: math.Inf(1), wantInside: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotX, gotY, ok := grid.GridPosition(tt.longitude, tt.latitude)
			if ok != tt.wantInside {
				t.Fatalf("GridPosition(%g,%g) inside = %v, want %v", tt.longitude, tt.latitude, ok, tt.wantInside)
			}
			if ok && (math.Abs(gotX-tt.wantX) > 1e-12 || math.Abs(gotY-tt.wantY) > 1e-12) {
				t.Errorf("GridPosition(%g,%g) = (%g,%g), want (%g,%g)", tt.longitude, tt.latitude, gotX, gotY, tt.wantX, tt.wantY)
			}
		})
	}
}
