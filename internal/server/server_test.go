package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"forecast/internal/archive/pmtiles"
	"forecast/internal/cache"
	"forecast/internal/catalog"
	"forecast/internal/resolver"
	"forecast/internal/tile"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHTTP(t *testing.T) {
	c, err := catalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h := New(resolver.Resolver{Catalog: c, Tolerance: 30 * time.Minute, StaleAfter: 12 * time.Hour})
	defer h.Close()
	get := func(path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w
	}
	get("/", 404)
	get("/v1/tiles/now/0/0/0.webp", 404)
	get("/v1/tiles/bad/0/0/0.webp", 400)
	get("/v1/tiles/now/0/1/0.webp", 400)
	get("/v1/forecast?time=1782864000000", 400)
	get("/v1/forecast?time=1782864000", 404)
	t.Run("archive", func(t *testing.T) {
		tool, err := exec.LookPath("go-pmtiles")
		if err != nil {
			t.Skip("missing go-pmtiles")
		}
		at := time.Unix(1782864000, 0)
		b := tile.Bounds{West: 9, East: 50, South: 30, North: 51}
		path := filepath.Join(c.Dir, "test.mbtiles")
		w, err := tile.NewMBTilesWriter(t.Context(), path, tile.MBTilesMetadata{Name: "cloud", Bounds: b, MinZoom: 6, MaxZoom: 6})
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		data := []byte("RIFF0000WEBPtest")
		if err = w.WriteTile(t.Context(), tile.EncodedTile{XYZ: tile.XYZ{Z: 6, X: 37, Y: 24}, Data: data}); err != nil {
			t.Fatal(err)
		}
		if err = w.Commit(); err != nil {
			t.Fatal(err)
		}
		if err = pmtiles.Convert(t.Context(), tool, path, filepath.Join(c.Dir, "valid.pmtiles")); err != nil {
			t.Fatal(err)
		}
		for i, name := range []string{"valid.pmtiles", "missing.pmtiles"} {
			if err = c.Put(t.Context(), catalog.Archive{File: name, Run: at, Valid: at, Bounds: b, MinZoom: 6, MaxZoom: 6, Priority: i}); err != nil {
				t.Fatal(err)
			}
		}
		get("/v1/data/1782864000/6/37/24.webp", 404)
		var meta struct {
			GridSize int
			Times    []int64
		}
		if err := json.Unmarshal(get("/v1/data/metadata", 200).Body.Bytes(), &meta); err != nil || meta.GridSize != 257 || len(meta.Times) != 0 {
			t.Fatal(meta, err)
		}
		var timeline struct{ Times []int64 }
		if err = json.Unmarshal(get("/v1/timeline", 200).Body.Bytes(), &timeline); err != nil || len(timeline.Times) != 1 {
			t.Fatal(timeline, err)
		}
		get("/v1/forecast?time=1782865800", 200)
		get("/v1/forecast?time=1782865801", 404)
		res := get("/v1/tiles/1782864000/6/37/24.webp", 200)
		if res.Header().Get("Content-Type") != "image/webp" || !bytes.Equal(res.Body.Bytes(), data) {
			t.Fatal(res)
		}
		etag := res.Header().Get("ETag")
		if etag != fmt.Sprintf("\"%x\"", sha256.Sum256(data)) {
			t.Fatal(etag)
		}
		conditional := func(tag string, want int) *httptest.ResponseRecorder {
			t.Helper()
			req := httptest.NewRequest("GET", "/v1/tiles/1782864000/6/37/24.webp", nil)
			req.Header.Set("If-None-Match", tag)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != want || w.Header().Get("ETag") == "" {
				t.Fatal(w)
			}
			if want == 304 && (w.Body.Len() != 0 || w.Header().Get("ETag") != etag || w.Header().Get("Cache-Control") != "no-cache") {
				t.Fatal(w)
			}
			return w
		}
		for _, tag := range []string{etag, "W/" + etag, "*", "\"other\", " + etag} {
			conditional(tag, 304)
		}
		if !bytes.Equal(conditional("\"old\"", 200).Body.Bytes(), data) {
			t.Fatal("missing payload")
		}
		metrics := get("/metrics", 200).Body.String()
		for _, want := range []string{`forecast_http_requests_total{code="304",route="GET /v1/tiles/{time}/{z}/{x}/{y}",source="regional"} 4`, "forecast_catalog_archives 2", "forecast_http_request_duration_seconds_bucket", `forecast_cache_hits_total{cache="tile"} 5`, "forecast_open_archives 1"} {
			if !strings.Contains(metrics, want) {
				t.Errorf("metric missing %q", want)
			}
		}
		if strings.Contains(metrics, "1782864000") || strings.Contains(metrics, "valid.pmtiles") {
			t.Fatal("unbounded metric labels")
		}
		t.Run("tile cache", func(t *testing.T) {
			reader := pmtiles.NewReader(2, 4096)
			defer reader.Close()
			a := api{Resolver: resolver.Resolver{Catalog: c}, reader: reader, tilesLRU: cache.New[tileKey, payload](1 << 20)}
			v := catalog.Archive{File: "valid.pmtiles", MaxZoom: 6}
			xyz := tile.XYZ{Z: 6, X: 37, Y: 24}
			first, id, err := a.read(v, xyz)
			if err != nil {
				t.Fatal(err)
			}
			second, id2, err := a.read(v, xyz)
			if err != nil || id != id2 || &first.body[0] != &second.body[0] {
				t.Fatal("tile was not reused", err)
			}
			if _, _, err = a.read(v, tile.XYZ{Z: 6, X: 37, Y: 25}); err == nil {
				t.Fatal("cache key ignored Y")
			}
			// The higher priority file appears after a fallback response was cached.
			original := filepath.Join(c.Dir, v.File)
			raw, err := os.ReadFile(original)
			if err != nil {
				t.Fatal(err)
			}
			replacement := bytes.Replace(raw, data, []byte("RIFF0000WEBPnext"), 1)
			higher := filepath.Join(c.Dir, "missing.pmtiles")
			if err = os.WriteFile(higher, replacement, 0600); err != nil {
				t.Fatal(err)
			}
			route := "/v1/tiles/1782864000/6/37/24.webp"
			updated := conditional(etag, 200)
			if updated.Header().Get("ETag") == etag || updated.Body.String() != "RIFF0000WEBPnext" {
				t.Fatal("new forecast hidden by cache")
			}
			if err = os.Rename(higher, original); err != nil {
				t.Fatal(err)
			}
			third, id3, err := a.read(v, xyz)
			if err != nil || id == id3 || string(third.body) != "RIFF0000WEBPnext" {
				t.Fatal("stale tile after replacement", err)
			}
			if err = os.Remove(original); err != nil {
				t.Fatal(err)
			}
			get(route, 503)
		})
		get("/v1/tiles/1782864000/6/1/1.webp", 404)
	})
}
