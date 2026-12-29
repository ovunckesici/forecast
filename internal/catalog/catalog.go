package catalog

import (
	"context"
	"database/sql"
	"errors"
	"forecast/internal/tile"
	_ "github.com/mattn/go-sqlite3"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

type Archive struct {
	File                       string
	Run, Valid                 time.Time
	Priority, MinZoom, MaxZoom int
	Bounds                     tile.Bounds
}
type Catalog struct {
	mu              sync.Mutex
	snapshot        atomic.Pointer[index]
	loads, failures atomic.Uint64

	db  *sql.DB
	Dir string
}

func Open(dir string) (*Catalog, error) {
	if dir == "" {
		return nil, errors.New("missing archive directory")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: filepath.Join(dir, "catalog.sqlite"), RawQuery: "_busy_timeout=5000"}
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS archives(
 file TEXT PRIMARY KEY, run INTEGER NOT NULL, valid INTEGER NOT NULL,
 priority INTEGER NOT NULL, minz INTEGER NOT NULL,maxz INTEGER NOT NULL,
 west REAL,south REAL,east REAL,north REAL);
 CREATE INDEX IF NOT EXISTS by_time ON archives(valid);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Catalog{db: db, Dir: dir}, nil
}
func (c *Catalog) Close() error { return c.db.Close() }
func (c *Catalog) Put(ctx context.Context, a Archive) error {
	if filepath.Base(a.File) != a.File || filepath.Ext(a.File) != ".pmtiles" || a.Valid.Before(a.Run) {
		return errors.New("invalid archive")
	}
	if _, err := tile.CalculatePyramidCoverage(a.Bounds, a.MinZoom, a.MaxZoom); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	b := a.Bounds
	_, err := c.db.ExecContext(ctx, `INSERT INTO archives VALUES(?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(file) DO UPDATE SET priority=excluded.priority`, a.File, a.Run.Unix(), a.Valid.Unix(), a.Priority, a.MinZoom, a.MaxZoom, b.West, b.South, b.East, b.North)
	if err == nil {
		c.snapshot.Store(nil)
	}
	return err
}

func (c *Catalog) query(ctx context.Context, start, end int64) ([]Archive, error) {
	rows, err := c.db.QueryContext(ctx, "SELECT file,run,valid,priority,minz,maxz,west,south,east,north FROM archives WHERE valid BETWEEN ? AND ? ORDER BY valid,rowid DESC", start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Archive
	for rows.Next() {
		var a Archive
		var run, valid int64
		b := &a.Bounds
		if err = rows.Scan(&a.File, &run, &valid, &a.Priority, &a.MinZoom, &a.MaxZoom, &b.West, &b.South, &b.East, &b.North); err != nil {
			return nil, err
		}
		a.Run = time.Unix(run, 0).UTC()
		a.Valid = time.Unix(valid, 0).UTC()
		list = append(list, a)
	}
	return list, rows.Err()
}

// Global reports whether the archive spans the complete Web Mercator world.
func (a Archive) Global() bool {
	b := a.Bounds
	return b.West <= -180 && b.East >= 180 && b.South <= -tile.MaxMercatorLatitude && b.North >= tile.MaxMercatorLatitude
}
func (a Archive) Source() string {
	if a.Global() {
		return "global"
	}
	return "regional"
}

// DataFile identifies the optional vertex grid paired with this overlay.
func (a Archive) DataFile() string { return "grid257-v1-" + a.File }
