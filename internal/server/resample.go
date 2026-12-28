package server

import (
	"fmt"
	"forecast/internal/catalog"
	"forecast/internal/rendering/webp"
	"forecast/internal/tile"
	"image"
	"image/color"
	"math"
)

func gridChild(src *image.NRGBA, xyz tile.XYZ, delta int) *image.NRGBA {
	n := src.Rect.Dx()
	scale := 1 << delta
	dst := image.NewNRGBA(src.Rect)
	axis := func(index, pixel int) (int, int, float64) {
		x := float64((index%scale)*(n-1)+pixel) / float64(scale)
		return int(x), min(n-1, int(x)+1), x - float64(int(x))
	}
	for y := range n {
		y0, y1, fy := axis(xyz.Y, y)
		for x := range n {
			x0, x1, fx := axis(xyz.X, x)

			var weight, value float64
			for k, w := range [4]float64{(1 - fx) * (1 - fy), fx * (1 - fy), (1 - fx) * fy, fx * fy} {
				p := src.NRGBAAt([2]int{x0, x1}[k%2], [2]int{y0, y1}[k/2])
				if p.A != 0 {
					weight += w
					value += float64(p.R) * w
				}
			}
			if weight > 0 {
				dst.SetNRGBA(x, y, color.NRGBA{R: uint8(math.Round(value / weight)), A: 255})
			}

		}
	}
	return dst
}

func child(parent *image.NRGBA, xyz tile.XYZ, delta int) *image.NRGBA {
	if delta <= 0 {
		return parent
	}
	if delta > tile.MaxZoom || parent == nil || parent.Rect.Dx() != parent.Rect.Dy() {
		return image.NewNRGBA(image.Rect(0, 0, tile.DefaultTileSize, tile.DefaultTileSize))
	}

	size := parent.Rect.Dx()
	if size == tile.DataSize {
		return gridChild(parent, xyz, delta)
	}
	factor := 1 << delta
	childX := xyz.X % factor
	childY := xyz.Y % factor
	result := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		sourceY := (childY*size + y) / factor
		for x := 0; x < size; x++ {
			sourceX := (childX*size + x) / factor
			sourceOffset := (sourceY-parent.Rect.Min.Y)*parent.Stride + (sourceX-parent.Rect.Min.X)*4
			destinationOffset := y*result.Stride + x*4
			copy(result.Pix[destinationOffset:destinationOffset+4], parent.Pix[sourceOffset:sourceOffset+4])
		}
	}
	return result
}

func combine(primary, background []byte, xyz tile.XYZ, bounds tile.Bounds) ([]byte, error) {
	if err := xyz.Validate(); err != nil {
		return nil, err
	}
	if err := bounds.Validate(); err != nil {
		return nil, err
	}
	regional, err := webp.DecodeTile(primary)
	if err != nil {
		return nil, fmt.Errorf("decode regional tile: %w", err)
	}
	global, err := webp.DecodeTile(background)
	if err != nil {
		return nil, fmt.Errorf("decode global tile: %w", err)
	}
	if regional.Rect.Size() != global.Rect.Size() {
		return nil, fmt.Errorf("tile dimensions do not match: %v and %v", regional.Rect.Size(), global.Rect.Size())
	}

	if regional.Rect.Dx() == tile.DataSize {
		// A valid clear-sky node must override any global cloud value.
		for i := 0; i < len(regional.Pix); i += 4 {
			if regional.Pix[i+3] == 0 {
				copy(regional.Pix[i:i+4], global.Pix[i:i+4])
			}
		}
		return webp.EncodeGrid(regional)
	}
	result := image.NewNRGBA(regional.Rect)
	width, height := regional.Rect.Dx(), regional.Rect.Dy()
	zoomScale := math.Exp2(float64(xyz.Z))
	west := tile.LongitudeToWorldX(bounds.West)
	east := tile.LongitudeToWorldX(bounds.East)
	north := tile.LatitudeToWorldY(bounds.North)
	south := tile.LatitudeToWorldY(bounds.South)
	for y := 0; y < height; y++ {
		worldY := (float64(xyz.Y) + (float64(y)+0.5)/float64(height)) / zoomScale
		insideY := worldY >= north && worldY < south
		for x := 0; x < width; x++ {
			worldX := (float64(xyz.X) + (float64(x)+0.5)/float64(width)) / zoomScale
			source := global
			if insideY && worldX >= west && worldX < east {
				source = regional
			}
			sourceOffset := y*source.Stride + x*4
			destinationOffset := y*result.Stride + x*4
			copy(result.Pix[destinationOffset:destinationOffset+4], source.Pix[sourceOffset:sourceOffset+4])
		}
	}
	return webp.EncodeLossless(result)
}

func (a api) fillBoundary(data payload, generation uint64, xyz tile.XYZ, local catalog.Archive, rest []catalog.Archive) (payload, string) {
	box, _ := xyz.Bounds()
	b := local.Bounds
	if local.Global() || (box.West >= b.West && box.East <= b.East && box.North <= b.North && box.South >= b.South) {
		return data, local.Source()
	}
	for _, v := range rest {
		if !v.Global() || !local.Valid.Equal(v.Valid) {
			continue
		}
		bg, bgID, err := a.read(v, xyz)
		if err != nil {
			continue
		}
		key := tileKey{primary: generation, background: bgID, xyz: xyz, bounds: b}
		merged, err := a.tilesLRU.Get(key, func() (payload, int64, error) {
			result, err := combine(data.body, bg.body, xyz, b)
			if err != nil {
				return payload{}, 0, err
			}
			return newPayload(result), int64(len(result)) + 320, nil
		})
		if err == nil {
			return merged, "regional+global"
		}
	}
	return data, local.Source()
}
