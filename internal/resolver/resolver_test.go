package resolver

import (
	"forecast/internal/catalog"
	"forecast/internal/tile"
	"testing"
	"time"
)

func TestCandidates(t *testing.T) {
	c, err := catalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	now := time.Unix(1782864000, 0).UTC()
	r := Resolver{c, 30 * time.Minute, 12 * time.Hour}
	local := tile.Bounds{West: 9, East: 50, South: 30, North: 51}
	world := tile.Bounds{West: -180, East: 180, South: -85, North: 85}
	for _, a := range []catalog.Archive{
		{File: "global.pmtiles", Valid: now, Run: now, Priority: 1, Bounds: world, MaxZoom: 6},
		{File: "older.pmtiles", Valid: now, Run: now.Add(-6 * time.Hour), Priority: 2, Bounds: local, MaxZoom: 6},
		{File: "regional.pmtiles", Valid: now, Run: now, Priority: 2, Bounds: local, MaxZoom: 6},
		{File: "stale.pmtiles", Valid: now, Run: now.Add(-24 * time.Hour), Priority: 3, Bounds: local, MaxZoom: 6},
		{File: "later.pmtiles", Valid: now.Add(time.Hour), Run: now, Priority: 3, Bounds: world, MaxZoom: 6},
	} {
		if err = c.Put(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	a, err := r.Candidates(t.Context(), now.Add(30*time.Minute), now, &tile.XYZ{Z: 6, X: 37, Y: 24})
	if err != nil || len(a) != 5 || a[0].File != "regional.pmtiles" || a[3].File != "stale.pmtiles" {
		t.Fatal(a, err)
	}
	a, err = r.Candidates(t.Context(), now, now, &tile.XYZ{Z: 6, X: 1, Y: 1})
	if err != nil || len(a) != 1 || a[0].File != "global.pmtiles" {
		t.Fatal(a, err)
	}
}
