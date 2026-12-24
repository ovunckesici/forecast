package server

import (
	"encoding/json"
	"forecast/internal/catalog"
	"forecast/internal/resolver"
	"forecast/internal/tile"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLiveTimeline(t *testing.T) {
	dir := t.TempDir()
	open := func() *catalog.Catalog {
		c, err := catalog.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	reader, writer := open(), open()
	h := NewWithRefresh(resolver.Resolver{Catalog: reader}, 1, 0, 0, 10*time.Millisecond)
	defer h.Close()
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w
	}
	get("/livez")
	get("/readyz")
	type timeline struct {
		Times     []int64
		Revisions map[int64]string
	}
	read := func() timeline {
		var data timeline
		if err := json.Unmarshal(get("/v1/timeline").Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	if len(read().Times) != 0 {
		t.Fatal("expected empty timeline")
	}
	put := func(file string, run, valid int64) {
		a := catalog.Archive{File: file + ".pmtiles", Run: time.Unix(run, 0), Valid: time.Unix(valid, 0), MaxZoom: 6, Bounds: tile.Bounds{West: 9, East: 50, South: 30, North: 51}}
		if err := writer.Put(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	waitFor := func(count int, previous string) timeline {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			data := read()
			if len(data.Times) == count && data.Revisions[10] != previous {
				return data
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("timeline did not refresh")
		return timeline{}
	}
	put("first", 0, 10)
	put("second", 0, 20)
	initial := waitFor(2, "")
	put("update", 10, 10)
	revised := waitFor(2, initial.Revisions[10])
	if revised.Revisions[20] != initial.Revisions[20] || revised.Revisions[20] == "" {
		t.Fatal("unrelated time invalidated")
	}
	put("third", 10, 30)
	latest := waitFor(3, "")
	if latest.Times[2] != 30 || latest.Revisions[10] != revised.Revisions[10] {
		t.Fatal(latest)
	}
}
