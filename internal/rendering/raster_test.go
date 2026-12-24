package rendering

import (
	"math"
	"testing"
)

func TestRenderOrientation(t *testing.T) {
	values := []float32{0, .25, .75, 1}
	for opts, want := range map[RasterOptions][4]uint8{
		{}:                         {0, 64, 191, 255},
		{FlipY: true}:              {191, 255, 0, 64},
		{FlipX: true}:              {64, 0, 255, 191},
		{FlipX: true, FlipY: true}: {255, 191, 64, 0},
	} {
		img, err := Render(values, 2, 2, CloudGrayscale, opts)
		if err != nil {
			t.Fatal(err)
		}
		for i, b := range want {
			if got := img.NRGBAAt(i%2, i/2).R; got != b {
				t.Errorf("%+v pixel %d: got %d want %d", opts, i, got, b)
			}
		}
	}
}

func TestRenderInvalid(t *testing.T) {
	for _, size := range [][2]int{{0, 1}, {1, -1}, {math.MaxInt, 2}, {1, 1}} {
		if _, err := Render(nil, size[0], size[1], CloudOverlay, RasterOptions{}); err == nil {
			t.Errorf("accepted %v", size)
		}
	}
	if _, err := Render([]float32{1}, 1, 1, nil, RasterOptions{}); err == nil {
		t.Error("accepted nil palette")
	}
}
