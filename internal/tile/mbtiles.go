package tile

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

type MBTilesMetadata struct {
	Name, Description string
	Bounds            Bounds
	MinZoom, MaxZoom  int
}

// MBTilesWriter is used by the single consumer of Pyramid.Generate.
// Always call Close, including after Commit.
type MBTilesWriter struct {
	db        *sql.DB
	tx        *sql.Tx
	insert    *sql.Stmt
	meta      MBTilesMetadata
	dir, path string
	count     int
}

func NewMBTilesWriter(ctx context.Context, path string, m MBTilesMetadata) (*MBTilesWriter, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(path) == "" {
		return nil, errors.New("archive name and path are required")
	}
	if _, err := CalculatePyramidCoverage(m.Bounds, m.MinZoom, m.MaxZoom); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err = os.Lstat(path); err == nil {
		return nil, os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), ".mbtiles-*")
	if err != nil {
		return nil, err
	}
	w := &MBTilesWriter{dir: dir, path: path, meta: m}
	if err = w.init(ctx); err != nil {
		return nil, errors.Join(err, w.Close())
	}
	return w, nil
}

func (w *MBTilesWriter) stagedPath() string { return filepath.Join(w.dir, "tiles.mbtiles") }

func (w *MBTilesWriter) init(ctx context.Context) error {
	uri := url.URL{Scheme: "file", Path: w.stagedPath()}
	db, err := sql.Open("sqlite3", uri.String())
	if err != nil {
		return err
	}
	w.db = db
	w.tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	_, err = w.tx.ExecContext(ctx, `
 CREATE TABLE metadata(name TEXT PRIMARY KEY, value TEXT NOT NULL);
 CREATE TABLE tiles(zoom_level INTEGER NOT NULL, tile_column INTEGER NOT NULL,
 tile_row INTEGER NOT NULL, tile_data BLOB NOT NULL,
 PRIMARY KEY(zoom_level,tile_column,tile_row));`)
	if err != nil {
		return err
	}
	m := w.meta
	b := m.Bounds
	for k, v := range map[string]string{
		"name": m.Name, "description": m.Description, "type": "overlay", "format": "webp",
		"minzoom": strconv.Itoa(m.MinZoom), "maxzoom": strconv.Itoa(m.MaxZoom),
		"bounds": fmt.Sprintf("%.7f,%.7f,%.7f,%.7f", b.West, b.South, b.East, b.North),
		"center": fmt.Sprintf("%.7f,%.7f,%d", (b.West+b.East)/2, (b.South+b.North)/2, m.MinZoom),
	} {
		if _, err = w.tx.ExecContext(ctx, "INSERT INTO metadata VALUES (?,?)", k, v); err != nil {
			return err
		}
	}
	w.insert, err = w.tx.PrepareContext(ctx, "INSERT INTO tiles VALUES (?,?,?,?)")
	return err
}

func (w *MBTilesWriter) WriteTile(ctx context.Context, t EncodedTile) error {
	if w.tx == nil {
		return sql.ErrTxDone
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	y, err := t.XYZ.TMSY()
	if err != nil {
		return err
	}
	if t.XYZ.Z < w.meta.MinZoom || t.XYZ.Z > w.meta.MaxZoom {
		return ErrInvalidZoom
	}
	if len(t.Data) == 0 {
		return errors.New("empty tile")
	}
	if _, err = w.insert.ExecContext(ctx, t.XYZ.Z, t.XYZ.X, y, t.Data); err != nil {
		return err
	}
	w.count++
	return nil
}

func (w *MBTilesWriter) Commit() error {
	if w.tx == nil {
		return sql.ErrTxDone
	}
	if w.count == 0 {
		return errors.New("empty MBTiles archive")
	}
	tx := w.tx
	w.tx = nil
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := w.db.Close(); err != nil {
		return err
	}
	w.db = nil
	// Publish only a complete database, without replacing a concurrent output.
	return os.Link(w.stagedPath(), w.path)
}

func (w *MBTilesWriter) Close() error {
	var err error
	if w.tx != nil {
		err = w.tx.Rollback()
		if errors.Is(err, sql.ErrTxDone) {
			err = nil
		}
		w.tx = nil
	}
	if w.db != nil {
		err = errors.Join(err, w.db.Close())
		w.db = nil
	}
	if w.dir != "" {
		err = errors.Join(err, os.RemoveAll(w.dir))
		w.dir = ""
	}
	return err
}
