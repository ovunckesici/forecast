package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"forecast/internal/catalog"
	"forecast/internal/rendering/webp"
	"forecast/internal/tile"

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
			return result, int64(len(body)) + 320, nil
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
		encoder := webp.EncodeLossless
		if img.Rect.Dx() == tile.DataSize {
			encoder = webp.EncodeGrid
		}
		body, err = encoder(child(img, xyz, delta))
		if err != nil {
			return payload{}, 0, err
		}
		result := newPayload(body)
		return result, int64(len(body)) + 320, nil
	})
	return result, generation, err
}
