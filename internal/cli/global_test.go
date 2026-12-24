package cli

import (
	"forecast/internal/catalog"
	"forecast/internal/rendering/webp"
	"forecast/internal/resolver"
	"forecast/internal/server"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestPublishRegionalGlobal(t *testing.T) {
	for _, tool := range []string{"ncgen", "go-pmtiles", "grib_copy"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " unavailable")
		}
	}
	input, err := filepath.Abs("../../testdata/GKT_20260701_00UTC_GLOBAL_TCC.grib")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(input); os.IsNotExist(err) {
		t.Skip("local GRIB fixture unavailable")
	}
	dir := prepareCommandTest(t)
	if err = os.WriteFile("cloud.cdl", []byte(`netcdf cloud {
 dimensions: time=1; latitude=2; longitude=2;
 variables:
 int time(time); time:units="hours since 2026-07-01T00:00:00";
 double latitude(latitude); double longitude(longitude);
 double tcc(time,latitude,longitude); tcc:units="0-1";
 data: time=1; latitude=30,51; longitude=9,50; tcc=0,0,0,0;
 }`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"ncgen", "-o", "local.nc", "cloud.cdl"}, {"grib_copy", "-w", "count=1/2", input, "world.grib"}} {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	for _, file := range []string{"local.nc", "world.grib"} {
		if _, _, err := executeForecastCommand(t, "publish", "-i", file, "-o", dir); err != nil {
			t.Fatal(err)
		}
	}
	c, err := catalog.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	handler := server.New(resolver.Resolver{Catalog: c, Tolerance: 30 * time.Minute, StaleAfter: 12 * time.Hour})
	defer handler.Close()
	check := func(path, source string) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/v1/tiles/"+path+".webp", nil))
		if w.Code != 200 || w.Header().Get("X-Forecast-Source") != source {
			t.Fatalf("%s: %d %v", path, w.Code, w.Header())
		}
		if _, err := webp.DecodeTile(w.Body.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	check("1782867600/6/37/24", "regional")
	check("1782867600/6/1/1", "global")
	check("1782867600/0/0/0", "regional+global")
	check("1782871200/6/37/24", "global")
	list, err := c.Range(t.Context(), 1782867600, 1782867600)
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	for _, v := range list {
		if !v.Global() {
			if err = os.Rename(filepath.Join(dir, v.File), filepath.Join(dir, "unavailable")); err != nil {
				t.Fatal(err)
			}
		}
	}
	check("1782867600/6/37/24", "global")
}
