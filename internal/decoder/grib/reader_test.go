package grib

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReducedGrid(t *testing.T) {
	g := Grid{lat: []float64{60, 10, -60}, rows: [][]float32{{0, 1}, {0, 1, 0, 1}, {1, 0}}}
	for _, p := range []struct {
		x, y float64
		want float32
	}{
		{90, 35, .75}, {-45, 10, .5}, {180, 10, 0}, {-180, 10, 0}, {0, -25, .5},
	} {
		if v, ok := g.Sample(p.x, p.y); !ok || v != p.want {
			t.Errorf("%+v got %v %v", p, v, ok)
		}
	}
	g.rows[1][1] = float32(math.NaN())
	if _, ok := g.Sample(45, 10); ok {
		t.Fatal("missing point interpolated")
	}
	if v, ok := g.Sample(0, 10); !ok || v != 0 {
		t.Fatal("valid clear sky lost")
	}
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("..", "..", "..", "testdata", name)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		t.Skip("local GRIB fixture unavailable")
	}
	return p
}
func TestGlobalGRIB1(t *testing.T) {
	stop := errors.New("first frame checked")
	err := Walk(t.Context(), fixture(t, "GKT_20260701_00UTC_GLOBAL_TCC.grib"), func(f Frame) error {
		if f.Run.Unix() != 1782864000 || f.Valid.Sub(f.Run) != time.Hour || len(f.Grid.rows) != 2560 {
			t.Fatal(f)
		}
		// Independent ecCodes grib_get -l at 0,180 and 0,270.
		for _, p := range []struct {
			x      float64
			lo, hi float32
		}{{180, .93, .95}, {-180, .93, .95}, {-90, .076, .102}} {
			if v, ok := f.Grid.Sample(p.x, 0); !ok || v < p.lo || v > p.hi {
				t.Fatal(p, v, ok)
			}
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
}

func TestMissingAtmosphereGRIB2(t *testing.T) {
	err := Walk(t.Context(), fixture(t, "fnl_20230101_06_00.grib2"), func(Frame) error {
		t.Fatal("pressure level or missing field selected")
		return nil
	})
	if !errors.Is(err, ErrNoCloud) {
		t.Fatal(err)
	}
}
