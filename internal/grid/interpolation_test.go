package grid

import (
	"math"
	"testing"
)

func TestRegularGridSample(t *testing.T) {
	tests := []struct {
		name      string
		values    []float32
		longitude float64
		latitude  float64
		want      float32
		wantValid bool
	}{
		{name: "bilinear center", values: []float32{0, 10, 20, 30}, longitude: 0.5, latitude: 0.5, want: 15, wantValid: true},
		{name: "weighted interior", values: []float32{0, 10, 20, 30}, longitude: 0.25, latitude: 0.75, want: 17.5, wantValid: true},
		{name: "origin corner", values: []float32{1, 2, 3, 4}, longitude: 0, latitude: 0, want: 1, wantValid: true},
		{name: "last corner", values: []float32{1, 2, 3, 4}, longitude: 1, latitude: 1, want: 4, wantValid: true},
		{name: "descending axes", values: []float32{1, 2, 3, 4}, longitude: 0.5, latitude: 0.5, want: 2.5, wantValid: true},
		{name: "outside grid", values: []float32{1, 2, 3, 4}, longitude: 1.1, latitude: 0.5, wantValid: false},
		{name: "positive weight nan", values: []float32{1, float32(math.NaN()), 3, 4}, longitude: 0.5, latitude: 0, wantValid: false},
		{name: "positive weight infinity", values: []float32{1, 2, float32(math.Inf(1)), 4}, longitude: 0, latitude: 0.5, wantValid: false},
		{name: "zero weight invalid neighbors ignored", values: []float32{5, float32(math.NaN()), float32(math.Inf(1)), 9}, longitude: 0, latitude: 0, want: 5, wantValid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := NewRegularGrid([]float64{0, 1}, []float64{0, 1}, tt.values)
			if err != nil {
				t.Fatalf("NewRegularGrid() error = %v", err)
			}
			got, valid := g.Sample(tt.longitude, tt.latitude)
			if valid != tt.wantValid {
				t.Fatalf("Sample(%g,%g) valid = %v, want %v", tt.longitude, tt.latitude, valid, tt.wantValid)
			}
			if valid && math.Abs(float64(got-tt.want)) > 1e-6 {
				t.Errorf("Sample(%g,%g) = %g, want %g", tt.longitude, tt.latitude, got, tt.want)
			}
		})
	}
}
