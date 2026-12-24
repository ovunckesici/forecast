package rendering

import (
	"image/color"
	"math"
	"testing"
)

func TestCloudPalettes(t *testing.T) {
	for v, b := range map[float32]uint8{0: 0, 0.25: 64, 0.5: 128, 0.75: 191, 1: 255} {
		if got := CloudGrayscale(v); got != (color.NRGBA{R: b, G: b, B: b, A: 255}) {
			t.Errorf("grayscale(%v)=%v", v, got)
		}
		if got := CloudOverlay(v); got != (color.NRGBA{R: 255, G: 255, B: 255, A: b}) {
			t.Errorf("overlay(%v)=%v", v, got)
		}
	}
	for _, v := range []float32{-1, 2, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if CloudOverlay(v).A != 0 || CloudGrayscale(v).A != 0 {
			t.Errorf("expected transparent pixel for %v", v)
		}
	}
}
