package server

import (
	"forecast/internal/catalog"
	"forecast/internal/rendering/webp"
	"forecast/internal/tile"
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestGeographicMask(t *testing.T) {
	encode := func(alpha uint8) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
		draw.Draw(img, img.Rect, image.NewUniform(color.NRGBA{255, 255, 255, alpha}), image.Point{}, draw.Src)
		data, err := webp.EncodeLossless(img)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	data, err := combine(encode(0), encode(210), tile.XYZ{}, tile.Bounds{West: 0, East: 180, South: -85, North: 85})
	if err != nil {
		t.Fatal(err)
	}
	img, err := webp.DecodeTile(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.NRGBAAt(127, 128).A != 210 || img.NRGBAAt(128, 128).A != 0 {
		t.Fatal("clear regional sky must override cloudy global pixels")
	}
}
func TestGlobalOverzoom(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	draw.Draw(img, image.Rect(128, 128, 256, 256), image.NewUniform(color.NRGBA{255, 255, 255, 220}), image.Point{}, draw.Src)
	got := child(img, tile.XYZ{Z: 6, X: 3, Y: 3}, 2)
	if got.NRGBAAt(100, 100).A != 220 {
		t.Fatal("wrong parent quadrant")
	}
	if (catalog.Archive{Bounds: tile.Bounds{West: 9, East: 50, South: 30, North: 51}}).Global() {
		t.Fatal("regional classified as global")
	}
}

func TestGridOverzoomAndMask(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 257, 257))
	for y := range 257 {
		for x := range 257 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(min(255, x)), A: 255})
		}
	}
	a := child(src, tile.XYZ{Z: 1}, 1)
	b := child(src, tile.XYZ{Z: 1, X: 1}, 1)
	for y := range 257 {
		if a.NRGBAAt(256, y) != b.NRGBAAt(0, y) || a.NRGBAAt(256, y).R != 128 {
			t.Fatal("overzoom seam")
		}
	}
	if a.NRGBAAt(1, 0).R != 1 {
		t.Fatal("expected rounded midpoint")
	}
	a.SetNRGBA(1, 0, color.NRGBA{})
	encode := func(img *image.NRGBA) []byte {
		v, err := webp.EncodeLossless(img)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	data, err := combine(encode(a), encode(b), tile.XYZ{}, tile.Bounds{West: 0, East: 180, South: -85, North: 85})
	if err != nil {
		t.Fatal(err)
	}
	img, err := webp.DecodeTile(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.NRGBAAt(0, 0) != (color.NRGBA{A: 255}) || img.NRGBAAt(1, 0) != b.NRGBAAt(1, 0) {
		t.Fatal("missing data and clear sky confused")
	}
}
