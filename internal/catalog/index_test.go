package catalog

import (
	"context"
	"errors"
	"forecast/internal/tile"
	"sync"
	"testing"
	"time"
)

func testCatalog(t *testing.T, dir string) *Catalog {
	t.Helper()
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
func testArchive(name string, ts int64) Archive {
	return Archive{File: name + ".pmtiles", Valid: time.Unix(ts, 0), Run: time.Unix(0, 0), Bounds: tile.Bounds{West: 9, East: 50, South: 30, North: 51}}
}
func TestIndex(t *testing.T) {
	c := testCatalog(t, t.TempDir())
	ctx := t.Context()
	for _, a := range []Archive{testArchive("c", 30), testArchive("a", 10), testArchive("b", 20), testArchive("d", 20)} {
		if err := c.Put(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		rows, err := c.Range(ctx, 10, 20)
		if err != nil || len(rows) != 3 || rows[0].File != "a.pmtiles" || rows[1].File != "d.pmtiles" {
			t.Fatal(rows, err)
		}
		rows[0].File = "modified"
	}
	if n, loads, _ := c.Stats(); n != 4 || loads != 1 {
		t.Fatal(n, loads)
	}
	a := testArchive("b", 20)
	a.Priority = 55
	if err := c.Put(ctx, a); err != nil {
		t.Fatal(err)
	}
	rows, err := c.Range(ctx, 20, 20)
	if err != nil || len(rows) != 2 || rows[1].Priority != 55 {
		t.Fatal(rows, err)
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = c.Range(cancelCtx, 0, 100); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = c.db.Exec("DROP TABLE archives"); err != nil {
		t.Fatal(err)
	}
	if err = c.Refresh(ctx); err == nil {
		t.Fatal("expected failed refresh")
	}
	rows, err = c.Range(ctx, 10, 30)
	if err != nil || len(rows) != 4 {
		t.Fatal("snapshot lost", err)
	}
	if _, _, fails := c.Stats(); fails != 1 {
		t.Fatal(fails)
	}
}
func TestExternalPublish(t *testing.T) {
	dir := t.TempDir()
	c, p := testCatalog(t, dir), testCatalog(t, dir)
	if err := c.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := p.Put(t.Context(), testArchive("a", 10)); err != nil {
		t.Fatal(err)
	}
	stop := c.Watch(5 * time.Millisecond)
	defer stop()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				rows, err := c.Range(t.Context(), 0, 10)
				if err != nil {
					t.Error(err)
					return
				}
				if len(rows) == 1 {
					return
				}
				time.Sleep(time.Millisecond)
			}
			t.Error("external commit not visible")
		})
	}
	wg.Wait()
}
