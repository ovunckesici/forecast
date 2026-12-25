package server

import (
	"encoding/binary"
	"errors"
	"forecast/internal/archive/pmtiles"
	"forecast/internal/cache"
	"forecast/internal/catalog"
	"forecast/internal/rendering/webp"
	"forecast/internal/resolver"
	"forecast/internal/tile"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
)

func writeTestPMTiles(t *testing.T, path string, body []byte) {
	t.Helper()

	leafDirectory := append([]byte{1, 0, 1}, encodeVarint(uint64(len(body)))...)
	leafDirectory = append(leafDirectory, 1)
	rootDirectory := append([]byte{1, 0, 0}, encodeVarint(uint64(len(leafDirectory)))...)
	rootDirectory = append(rootDirectory, 1)

	rootOffset := uint64(127)
	leafOffset := rootOffset + uint64(len(rootDirectory))
	tileOffset := leafOffset + uint64(len(leafDirectory))
	header := make([]byte, 127)
	copy(header, "PMTiles\x03")
	header[97], header[98], header[99] = 1, 1, 4
	for offset, value := range map[int]uint64{
		8:  rootOffset,
		16: uint64(len(rootDirectory)),
		40: leafOffset,
		48: uint64(len(leafDirectory)),
		56: tileOffset,
		64: uint64(len(body)),
	} {
		binary.LittleEndian.PutUint64(header[offset:offset+8], value)
	}

	data := append(header, rootDirectory...)
	data = append(data, leafDirectory...)
	data = append(data, body...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func encodeVarint(value uint64) []byte {
	var buffer [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(buffer[:], value)
	return buffer[:n]
}

func solidTile(t *testing.T, alpha uint8) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, tile.DefaultTileSize, tile.DefaultTileSize))
	draw.Draw(img, img.Rect, image.NewUniform(color.NRGBA{R: 220, G: 180, B: 80, A: alpha}), image.Point{}, draw.Src)
	body, err := webp.EncodeLossless(img)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func newTestAPI(t *testing.T, files int) api {
	t.Helper()
	catalogStore, err := catalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reader := pmtiles.NewReader(files, 1<<20)
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
		if err := catalogStore.Close(); err != nil {
			t.Error(err)
		}
	})
	return api{
		Resolver: resolver.Resolver{Catalog: catalogStore},
		reader:   reader,
		tilesLRU: cache.New[tileKey, payload](1 << 20),
	}
}

func TestReadCachesAndInvalidatesReplacedArchive(t *testing.T) {
	a := newTestAPI(t, 1)
	path := filepath.Join(a.Catalog.Dir, "global.pmtiles")
	world := tile.Bounds{West: -180, East: 180, South: -tile.MaxMercatorLatitude, North: tile.MaxMercatorLatitude}
	archive := catalog.Archive{File: filepath.Base(path), MaxZoom: 0, Bounds: world}
	xyz := tile.XYZ{}
	writeTestPMTiles(t, path, solidTile(t, 100))

	first, generation, err := a.read(archive, xyz)
	if err != nil {
		t.Fatal(err)
	}
	second, generation2, err := a.read(archive, xyz)
	if err != nil || generation2 != generation || &first.body[0] != &second.body[0] {
		t.Fatal("tile was not reused", err)
	}
	if first.etag == "" {
		t.Fatal("missing ETag")
	}

	replacement := filepath.Join(a.Catalog.Dir, "replacement.pmtiles")
	writeTestPMTiles(t, replacement, solidTile(t, 220))
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	third, generation3, err := a.read(archive, xyz)
	if err != nil {
		t.Fatal(err)
	}
	if generation3 == generation || third.etag == first.etag || &third.body[0] == &first.body[0] {
		t.Fatal("replacement archive reused stale tile data")
	}
}

func TestReadGlobalOverzoomUsesParentQuadrant(t *testing.T) {
	a := newTestAPI(t, 1)
	path := filepath.Join(a.Catalog.Dir, "global.pmtiles")
	img := image.NewNRGBA(image.Rect(0, 0, tile.DefaultTileSize, tile.DefaultTileSize))
	draw.Draw(img, image.Rect(128, 128, 256, 256), image.NewUniform(color.NRGBA{R: 10, G: 20, B: 30, A: 220}), image.Point{}, draw.Src)
	body, err := webp.EncodeLossless(img)
	if err != nil {
		t.Fatal(err)
	}
	writeTestPMTiles(t, path, body)
	archive := catalog.Archive{
		File:    filepath.Base(path),
		MaxZoom: 0,
		Bounds:  tile.Bounds{West: -180, East: 180, South: -tile.MaxMercatorLatitude, North: tile.MaxMercatorLatitude},
	}

	got, _, err := a.read(archive, tile.XYZ{Z: 2, X: 3, Y: 3})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := webp.DecodeTile(got.body)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.NRGBAAt(100, 100).A != 220 {
		t.Fatal("overzoom did not select the lower-right parent quadrant")
	}
}

func TestFillBoundaryCachesMergeAndPreservesTransparentPixels(t *testing.T) {
	a := newTestAPI(t, 2)
	globalPath := filepath.Join(a.Catalog.Dir, "global.pmtiles")
	writeTestPMTiles(t, globalPath, solidTile(t, 210))
	global := catalog.Archive{
		File:    filepath.Base(globalPath),
		MaxZoom: 0,
		Bounds:  tile.Bounds{West: -180, East: 180, South: -tile.MaxMercatorLatitude, North: tile.MaxMercatorLatitude},
	}
	primary := newPayload(solidTile(t, 0))
	regional := catalog.Archive{
		Bounds: tile.Bounds{West: 0, East: 180, South: -85, North: 85},
	}
	xyz := tile.XYZ{}

	first, source := a.fillBoundary(primary, 42, xyz, regional, []catalog.Archive{global})
	if source != "regional+global" {
		t.Fatalf("source = %q, want regional+global", source)
	}
	img, err := webp.DecodeTile(first.body)
	if err != nil {
		t.Fatal(err)
	}
	if img.NRGBAAt(127, 128).A != 210 || img.NRGBAAt(128, 128).A != 0 {
		t.Fatal("geographic merge did not preserve the regional transparent pixel")
	}
	second, _ := a.fillBoundary(primary, 42, xyz, regional, []catalog.Archive{global})
	if &first.body[0] != &second.body[0] || first.etag != second.etag || a.tilesLRU.Stats().Hits < 2 {
		t.Fatal("merged or background tile was not cached")
	}
}

func TestFillBoundaryKeepsRegionalWhenMergeFails(t *testing.T) {
	a := newTestAPI(t, 1)
	globalPath := filepath.Join(a.Catalog.Dir, "global.pmtiles")
	writeTestPMTiles(t, globalPath, []byte("RIFF0000WEBPnot-a-valid-image"))
	global := catalog.Archive{
		File:    filepath.Base(globalPath),
		MaxZoom: 0,
		Bounds:  tile.Bounds{West: -180, East: 180, South: -tile.MaxMercatorLatitude, North: tile.MaxMercatorLatitude},
	}
	primary := newPayload(solidTile(t, 90))
	regional := catalog.Archive{Bounds: tile.Bounds{West: 0, East: 180, South: -85, North: 85}}
	got, source := a.fillBoundary(primary, 42, tile.XYZ{}, regional, []catalog.Archive{global})
	if source != "regional" || &got.body[0] != &primary.body[0] {
		t.Fatal("merge failure should preserve the regional tile")
	}
}

func TestReadMissingTileReturnsPMTilesMissingError(t *testing.T) {
	a := newTestAPI(t, 1)
	path := filepath.Join(a.Catalog.Dir, "global.pmtiles")
	writeTestPMTiles(t, path, solidTile(t, 100))
	archive := catalog.Archive{
		File:    filepath.Base(path),
		MaxZoom: 1,
		Bounds:  tile.Bounds{West: 0, East: 10, South: 0, North: 10},
	}
	if _, _, err := a.read(archive, tile.XYZ{Z: 1, X: 0, Y: 0}); !errors.Is(err, pmtiles.ErrMissing) {
		t.Fatalf("read missing tile error = %v, want %v", err, pmtiles.ErrMissing)
	}
}
