package rendering

import (
	"image/color"
	"math"
)

type Palette func(float32) color.NRGBA

func validCloudValue(v float32) bool { return v >= 0 && v <= 1 }
func normalizedByte(v float32) uint8 { return uint8(math.Round(float64(v) * 255)) }

func CloudGrayscale(value float32) color.NRGBA {
	if !validCloudValue(value) {
		return color.NRGBA{}
	}
	b := normalizedByte(value)
	return color.NRGBA{R: b, G: b, B: b, A: 255}
}

func CloudOverlay(value float32) color.NRGBA {
	if !validCloudValue(value) {
		return color.NRGBA{}
	}
	return color.NRGBA{R: 255, G: 255, B: 255, A: normalizedByte(value)}
}

// CloudData stores normalized TCC in red. Alpha distinguishes clear sky from missing data.
func CloudData(value float32) color.NRGBA {
	if !validCloudValue(value) {
		return color.NRGBA{}
	}
	return color.NRGBA{R: normalizedByte(value), A: 255}
}
