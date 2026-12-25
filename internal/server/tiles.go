package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"forecast/internal/catalog"
	"forecast/internal/rendering/webp"
	"forecast/internal/tile"
	"image"
	"math"
	"path/filepath"
)

type payload struct {
	body []byte
	etag string
}

func newPayload(body []byte) payload {
	hash := sha256.Sum256(body)
	return payload{
		body: body,
		etag: `"` + hex.EncodeToString(hash[:]) + `"`,
	}
}

func (a api) read(v catalog.Archive, xyz tile.XYZ) (payload, uint64, error) {
	file, err := a.reader.Acquire(filepath.Join(a.Catalog.Dir, v.File))
	if err != nil {
		return payload{}, 0, err
	}
	defer file.Release()

	generation := file.Generation()
	result, err := a.tilesLRU.Get(tileKey{
		primary: generation,
		xyz:     xyz,
	}, func() (payload, int64, error) {
		if xyz.Z <= v.MaxZoom {
			body, err := file.ReadTile(xyz)
			if err != nil {
				return payload{}, 0, err
			}
			result := newPayload(body)
			return result, int64(len(body)), nil
		}

		if !v.Global() {
			return payload{}, 0, fmt.Errorf("cannot overzoom regional archive %q", v.File)
		}
		delta := xyz.Z - v.MaxZoom
		parent, err := tile.NewXYZ(v.MaxZoom, xyz.X>>delta, xyz.Y>>delta)
		if err != nil {
			return payload{}, 0, err
		}
		body, err := file.ReadTile(parent)
		if err != nil {
			return payload{}, 0, err
		}
		img, err := webp.DecodeTile(body)
		if err != nil {
			return payload{}, 0, err
		}
		body, err = webp.EncodeLossless(child(img, xyz, delta))
		if err != nil {
			return payload{}, 0, err
		}
		result := newPayload(body)
		return result, int64(len(body)), nil
	})
	return result, generation, err
}

func (a api) fillBoundary(
	primary payload,
	generation uint64,
	xyz tile.XYZ,
	archive catalog.Archive,
	fallbacks []catalog.Archive,
) (payload, string) {
	if archive.Global() {
		return primary, archive.Source()
	}

	for _, fallback := range fallbacks {
		if !fallback.Global() {
			continue
		}
		background, backgroundGeneration, err := a.read(fallback, xyz)
		if err != nil {
			continue
		}

		merged, err := a.tilesLRU.Get(tileKey{
			primary:    generation,
			background: backgroundGeneration,
			xyz:        xyz,
			bounds:     archive.Bounds,
		}, func() (payload, int64, error) {
			body, err := combine(primary.body, background.body, xyz, archive.Bounds)
			if err != nil {
				return payload{}, 0, err
			}
			result := newPayload(body)
			return result, int64(len(body)), nil
		})
		if err != nil {
			continue
		}
		return merged, "regional+global"
	}

	return primary, archive.Source()
}

func child(parent *image.NRGBA, xyz tile.XYZ, delta int) *image.NRGBA {
	if delta <= 0 {
		return parent
	}
	if delta > tile.MaxZoom || parent == nil || parent.Rect.Dx() != parent.Rect.Dy() {
		return image.NewNRGBA(image.Rect(0, 0, tile.DefaultTileSize, tile.DefaultTileSize))
	}

	size := parent.Rect.Dx()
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
