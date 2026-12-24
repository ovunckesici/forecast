package netcdf

import (
	"testing"
	"time"
)

func TestForecastClock(t *testing.T) {
	run, v, err := decodeTimes("hours since 2026-07-01T00:00:00", []float64{0, 1.5, 71})
	if err != nil || run.Unix() != 1782864000 || v[1].Sub(run) != 90*time.Minute || v[2].Sub(run) != 71*time.Hour {
		t.Fatal(run, v, err)
	}
	for _, units := range []string{"hours", "years since 2026-07-01T00:00:00"} {
		if _, _, err = decodeTimes(units, []float64{0}); err == nil {
			t.Fatal(units)
		}
	}
	if _, _, err = decodeTimes("hours since 2026-07-01T00:00:00", []float64{1, 0}); err == nil {
		t.Fatal("unordered axis")
	}
}
