package tile

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMBTilesWriter(t *testing.T) {
	ctx := t.Context()
	m := MBTilesMetadata{Name: "tcc", Bounds: Bounds{West: 9, East: 50, South: 30, North: 51}, MaxZoom: 6}
	path := filepath.Join(t.TempDir(), "cloud.mbtiles")
	w, err := NewMBTilesWriter(ctx, path, m)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	tile := EncodedTile{XYZ: XYZ{Z: 6, X: 37, Y: 24}, Data: []byte("payload")}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err = w.WriteTile(canceled, tile); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err = w.WriteTile(ctx, tile); err != nil {
		t.Fatal(err)
	}
	if err = w.WriteTile(ctx, tile); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("published before commit")
	}
	if err = w.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = w.WriteTile(ctx, tile); !errors.Is(err, sql.ErrTxDone) {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = NewMBTilesWriter(ctx, path, m); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var format, data string
	err = db.QueryRow("SELECT tile_data,(SELECT value FROM metadata WHERE name='format') FROM tiles WHERE zoom_level=6 AND tile_column=37 AND tile_row=39").Scan(&data, &format)
	if err != nil || data != "payload" || format != "webp" {
		t.Fatalf("%q %q %v", data, format, err)
	}
}

func TestMBTilesRollback(t *testing.T) {
	dir := t.TempDir()
	w, err := NewMBTilesWriter(t.Context(), filepath.Join(dir, "a.mbtiles"), MBTilesMetadata{Name: "tcc", Bounds: Bounds{West: 9, East: 50, South: 30, North: 51}})
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Commit(); err == nil {
		t.Fatal("empty archive committed")
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
