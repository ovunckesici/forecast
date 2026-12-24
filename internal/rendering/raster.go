package rendering

import (
	"errors"
	"fmt"
	"image"
	"math"
)

type RasterOptions struct {
	FlipX bool
	FlipY bool
}

// Render preserves the source grid resolution and applies the requested axis flips.
func Render(values []float32, width, height int, palette Palette, opts RasterOptions) (*image.NRGBA, error) {
	if width <= 0 || height <= 0 || width > math.MaxInt/4/height {
		return nil, fmt.Errorf("invalid raster dimensions: %dx%d", width, height)
	}
	if palette == nil {
		return nil, errors.New("palette is required")
	}
	if len(values) != width*height {
		return nil, fmt.Errorf("invalid raster length: got %d, want %d", len(values), width*height)
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		sy := y
		if opts.FlipY {
			sy = height - 1 - y
		}
		row := values[sy*width : (sy+1)*width]
		for x := range width {
			sx := x
			if opts.FlipX {
				sx = width - 1 - x
			}
			img.SetNRGBA(x, y, palette(row[sx]))
		}
	}
	return img, nil
}
