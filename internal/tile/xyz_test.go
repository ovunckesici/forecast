package tile

import (
	"errors"
	"testing"
)

func TestNewXYZAndValidate(t *testing.T) {
	tests := []struct {
		name    string
		z, x, y int
		want    XYZ
		wantErr error
	}{
		{name: "world tile", z: 0, x: 0, y: 0, want: XYZ{}},
		{name: "maximum zoom tile", z: MaxZoom, x: (1 << MaxZoom) - 1, y: (1 << MaxZoom) - 1, want: XYZ{X: (1 << MaxZoom) - 1, Y: (1 << MaxZoom) - 1, Z: MaxZoom}},
		{name: "negative zoom", z: -1, wantErr: ErrInvalidZoom},
		{name: "zoom above maximum", z: MaxZoom + 1, wantErr: ErrInvalidZoom},
		{name: "negative x", z: 2, x: -1, y: 0, wantErr: ErrInvalidX},
		{name: "x at exclusive bound", z: 2, x: 4, y: 0, wantErr: ErrInvalidX},
		{name: "negative y", z: 2, x: 0, y: -1, wantErr: ErrInvalidY},
		{name: "y at exclusive bound", z: 2, x: 0, y: 4, wantErr: ErrInvalidY},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewXYZ(tt.z, tt.x, tt.y)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewXYZ(%d,%d,%d) error = %v, want %v", tt.z, tt.x, tt.y, err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Errorf("NewXYZ() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestXYZValidateStringAndTMSY(t *testing.T) {
	tests := []struct {
		name       string
		tile       XYZ
		wantTMSY   int
		wantString string
		wantErr    error
	}{
		{name: "top row", tile: XYZ{X: 0, Y: 0, Z: 2}, wantTMSY: 3, wantString: "2/0/0"},
		{name: "bottom row", tile: XYZ{X: 3, Y: 3, Z: 2}, wantTMSY: 0, wantString: "2/3/3"},
		{name: "invalid tile", tile: XYZ{X: 0, Y: 2, Z: 1}, wantString: "1/0/2", wantErr: ErrInvalidY},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tile.String(); got != tt.wantString {
				t.Errorf("String() = %q, want %q", got, tt.wantString)
			}
			got, err := tt.tile.TMSY()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("TMSY() error = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got != tt.wantTMSY {
				t.Errorf("TMSY() = %d, want %d", got, tt.wantTMSY)
			}
		})
	}
}
