package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"forecast/internal/catalog"
	"forecast/internal/resolver"
	"forecast/internal/tile"
)

func TestHourlyArchivesServeEveryMinute(t *testing.T) {
	c, validTimes, bodies := writeTimeSelectionArchives(t)
	h := newTimeSelectionHandler(t, c, 90*time.Minute)

	for minute := 0; minute <= 6*60; minute++ {
		requested := validTimes[0].Add(time.Duration(minute) * time.Minute)
		wantIndex := 0
		for i := 1; i < len(validTimes); i++ {
			if validTimes[i].Sub(requested).Abs() < validTimes[wantIndex].Sub(requested).Abs() {
				wantIndex = i
			}
		}
		wantValid := validTimes[wantIndex]
		requestTime := requested.Unix()

		tilePath := fmt.Sprintf("/v1/tiles/%d/0/0/0.webp", requestTime)
		tileResponse := httptest.NewRecorder()
		h.ServeHTTP(tileResponse, httptest.NewRequest("GET", tilePath, nil))
		if tileResponse.Code != 200 || !bytes.Equal(tileResponse.Body.Bytes(), bodies[wantIndex]) {
			t.Fatalf("tile at %s: status=%d body=%q, want status=200 body=%q", requested.Format("15:04"), tileResponse.Code, tileResponse.Body.Bytes(), bodies[wantIndex])
		}
		if got := tileResponse.Header().Get("X-Valid-Time"); got != wantValid.Format(time.RFC3339) {
			t.Fatalf("tile at %s: X-Valid-Time=%q, want %q", requested.Format("15:04"), got, wantValid.Format(time.RFC3339))
		}

		metadataPath := fmt.Sprintf("/v1/forecast?time=%d", requestTime)
		metadataResponse := httptest.NewRecorder()
		h.ServeHTTP(metadataResponse, httptest.NewRequest("GET", metadataPath, nil))
		if metadataResponse.Code != 200 {
			t.Fatalf("metadata at %s: status=%d body=%q", requested.Format("15:04"), metadataResponse.Code, metadataResponse.Body.Bytes())
		}
		var metadata struct {
			ValidTime     time.Time
			OffsetSeconds int64
			Available     bool
		}
		if err := json.Unmarshal(metadataResponse.Body.Bytes(), &metadata); err != nil {
			t.Fatalf("metadata at %s: %v", requested.Format("15:04"), err)
		}
		if !metadata.Available || !metadata.ValidTime.Equal(wantValid) || metadata.OffsetSeconds != wantValid.Unix()-requestTime {
			t.Fatalf("metadata at %s: got valid=%s offset=%d available=%t, want valid=%s offset=%d available=true", requested.Format("15:04"), metadata.ValidTime, metadata.OffsetSeconds, metadata.Available, wantValid, wantValid.Unix()-requestTime)
		}
	}
}

func TestTimeSelectionToleranceBoundaries(t *testing.T) {
	c, validTimes, _ := writeTimeSelectionArchives(t)
	base := validTimes[0]

	for _, test := range []struct {
		name      string
		tolerance time.Duration
		at        time.Time
		status    int
	}{
		{"default lower boundary", 90 * time.Minute, base.Add(-90 * time.Minute), 200},
		{"default outside lower boundary", 90 * time.Minute, base.Add(-90*time.Minute - time.Second), 404},
		{"default upper boundary", 90 * time.Minute, validTimes[2].Add(90 * time.Minute), 200},
		{"default outside upper boundary", 90 * time.Minute, validTimes[2].Add(90*time.Minute + time.Second), 404},
		{"explicit 30m boundary", 30 * time.Minute, base.Add(30 * time.Minute), 200},
		{"explicit 30m outside boundary", 30 * time.Minute, base.Add(30*time.Minute + time.Second), 404},
		{"zero tolerance exact match", 0, base, 200},
		{"zero tolerance non-match", 0, base.Add(time.Second), 404},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newTimeSelectionHandler(t, c, test.tolerance)
			requestTime := test.at.Unix()
			for _, path := range []string{
				fmt.Sprintf("/v1/forecast?time=%d", requestTime),
				fmt.Sprintf("/v1/tiles/%d/0/0/0.webp", requestTime),
			} {
				response := httptest.NewRecorder()
				h.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
				if response.Code != test.status {
					t.Errorf("GET %s: status=%d, want %d", path, response.Code, test.status)
				}
			}
		})
	}
}

func writeTimeSelectionArchives(t *testing.T) (*catalog.Catalog, []time.Time, [][]byte) {
	t.Helper()
	c, err := catalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})

	base, err := time.Parse(time.RFC3339, "2026-07-01T06:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	validTimes := []time.Time{base, base.Add(3 * time.Hour), base.Add(6 * time.Hour)}
	bounds := tile.Bounds{West: -180, East: 180, South: -tile.MaxMercatorLatitude, North: tile.MaxMercatorLatitude}
	bodies := make([][]byte, len(validTimes))
	for i, valid := range validTimes {
		file := fmt.Sprintf("forecast-%d.pmtiles", i)
		bodies[i] = []byte(fmt.Sprintf("RIFF0000WEBPforecast-%d", i))
		writeTestPMTiles(t, filepath.Join(c.Dir, file), bodies[i])
		if err := c.Put(t.Context(), catalog.Archive{
			File: file, Run: valid, Valid: valid, Bounds: bounds, MaxZoom: 0,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return c, validTimes, bodies
}

func newTimeSelectionHandler(t *testing.T, c *catalog.Catalog, tolerance time.Duration) *Handler {
	t.Helper()
	h := NewWithRefresh(resolver.Resolver{Catalog: c, Tolerance: tolerance, StaleAfter: 12 * time.Hour}, 4, 1<<20, 1<<20, time.Hour)
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	return h
}
