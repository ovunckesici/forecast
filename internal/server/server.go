package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"forecast/internal/archive/pmtiles"
	"forecast/internal/cache"
	"forecast/internal/resolver"
	"forecast/internal/tile"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type tileKey struct {
	primary, background uint64
	xyz                 tile.XYZ
	bounds              tile.Bounds
}
type api struct {
	resolver.Resolver
	reader   *pmtiles.Reader
	tilesLRU *cache.LRU[tileKey, payload]
}
type Handler struct {
	http.Handler
	reader *pmtiles.Reader
	stop   func()
}

func (h *Handler) Close() error { h.stop(); return h.reader.Close() }

func New(r resolver.Resolver) *Handler {
	return NewWithCache(r, 64, 16<<20, 128<<20)
}
func NewWithCache(r resolver.Resolver, files int, directoryBytes, tileBytes int64) *Handler {
	return NewWithRefresh(r, files, directoryBytes, tileBytes, time.Second)
}
func NewWithRefresh(r resolver.Resolver, files int, directoryBytes, tileBytes int64, interval time.Duration) *Handler {
	a := api{r, pmtiles.NewReader(files, directoryBytes), cache.New[tileKey, payload](tileBytes)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Catalog.Ready(r.Context()); err != nil {
			http.Error(w, "catalog unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /v1/timeline", a.timeline)
	mux.HandleFunc("GET /v1/forecast", a.forecast)
	mux.HandleFunc("GET /v1/data/metadata", a.timeline)
	mux.HandleFunc("GET /v1/data/{time}/{z}/{x}/{y}", a.tiles)
	mux.HandleFunc("GET /v1/tiles/{time}/{z}/{x}/{y}", a.tiles)
	return &Handler{cors(a.instrument(mux)), a.reader, r.Catalog.Watch(interval)}
}
func jsonResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (a api) timeline(w http.ResponseWriter, r *http.Request) {
	list, err := a.Catalog.Range(r.Context(), 0, 253402300799)
	if err != nil {
		http.Error(w, "catalog unavailable", 500)
		return
	}
	times := []int64{}
	revisions := map[int64]string{}
	var lo, hi, step int64
	var zoom int
	grid := r.URL.Path == "/v1/data/metadata"
	for _, item := range list {
		if grid {
			item.File = item.DataFile()
			if _, err := os.Stat(filepath.Join(a.Catalog.Dir, item.File)); err != nil {
				continue
			}
		}
		zoom = max(zoom, item.MaxZoom)
		if item.Global() {
			zoom = max(zoom, 6)
		}
		t := item.Valid.Unix()
		// Include every candidate so late global coverage and revised runs invalidate only this hour.
		revisions[t] = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d|%d|%d|%d|%v", revisions[t], item.File, item.Priority, item.Run.Unix(), item.MinZoom, item.MaxZoom, item.Bounds))))
		if len(times) > 0 && t == hi {
			continue
		}
		switch len(times) {
		case 0:
			lo = t
		case 1:
			step = t - hi
		default:
			if step != t-hi {
				step = 0
			}
		}
		hi = t
		times = append(times, t)
	}
	meta := map[string]any{"minTime": time.Unix(lo, 0).UTC(), "maxTime": time.Unix(hi, 0).UTC(), "intervalSeconds": step, "times": times, "revisions": revisions, "maxZoom": zoom}
	if grid {
		meta["gridSize"] = tile.DataSize
		meta["encoding"] = "tcc-grid257-v1"
		meta["channels"] = map[string]string{"r": "TCC fraction = R/255", "a": "0 missing, 255 valid"}
		meta["sampling"] = "vertices"
	}
	jsonResponse(w, 200, meta)
}

func parseTime(s string, now time.Time) (time.Time, bool) {
	if s == "now" {
		return now.Truncate(time.Second), true
	}
	v, err := strconv.ParseInt(s, 10, 64)
	return time.Unix(v, 0).UTC(), err == nil && v >= 0 && v <= 253402300799
}
func (a api) forecast(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	at, ok := parseTime(r.URL.Query().Get("time"), now)
	if !ok {
		http.Error(w, "expected Unix seconds or now", 400)
		return
	}
	list, err := a.Candidates(r.Context(), at, now, nil)
	if err != nil {
		http.Error(w, "catalog unavailable", 500)
		return
	}
	for _, v := range list {
		if _, err = os.Stat(filepath.Join(a.Catalog.Dir, v.File)); err != nil {
			continue
		}
		jsonResponse(w, 200, map[string]any{"source": v.Source(), "requestedTime": at, "validTime": v.Valid, "runTime": v.Run, "leadHours": v.Valid.Sub(v.Run).Hours(), "offsetSeconds": v.Valid.Unix() - at.Unix(), "stale": a.Stale(v, now), "available": true})
		return
	}
	jsonResponse(w, 404, map[string]any{"requestedTime": at, "available": false})
}
func (a api) tiles(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	at, ok := parseTime(r.PathValue("time"), now)
	z, ez := strconv.Atoi(r.PathValue("z"))
	x, ex := strconv.Atoi(r.PathValue("x"))
	raw, webp := strings.CutSuffix(r.PathValue("y"), ".webp")
	y, ey := strconv.Atoi(raw)
	xyz, err := tile.NewXYZ(z, x, y)
	if !ok || !webp || ez != nil || ex != nil || ey != nil || err != nil {
		http.Error(w, "invalid time or XYZ", 400)
		return
	}
	list, err := a.Candidates(r.Context(), at, now, &xyz)
	if err != nil {
		http.Error(w, "catalog unavailable", 500)
		return
	}
	grid := strings.HasPrefix(r.URL.Path, "/v1/data/")
	if grid {
		for i := range list {
			list[i].File = list[i].DataFile()
		}
	}
	failed := false
	for i, v := range list {
		data, generation, err := a.read(v, xyz)
		if errors.Is(err, pmtiles.ErrMissing) || (grid && errors.Is(err, os.ErrNotExist)) {
			continue
		}
		if err != nil {
			failed = true
			continue
		}
		data, source := a.fillBoundary(data, generation, xyz, v, list[i+1:])
		w.Header().Set("X-Forecast-Source", source)
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Valid-Time", v.Valid.Format(time.RFC3339))
		w.Header().Set("X-Run-Time", v.Run.Format(time.RFC3339))
		w.Header().Set("X-Stale", strconv.FormatBool(a.Stale(v, now)))
		w.Header().Set("ETag", data.etag)
		// Avoid ServeContent's copy buffer for the common full response.
		if r.Header.Get("If-None-Match") == "" && r.Header.Get("If-Match") == "" && r.Header.Get("Range") == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(data.body)))
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
			} else {
				_, _ = w.Write(data.body)
			}
			return
		}
		http.ServeContent(w, r, "tile.webp", time.Time{}, bytes.NewReader(data.body))
		return
	}
	if failed {
		http.Error(w, "archive unavailable", 503)
		return
	}
	http.NotFound(w, r)
}
