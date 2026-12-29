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
		if _, _, err := executeForecastCommand(t, "publish", "--data-tiles", "-i", file, "-o", dir); err != nil {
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
		for route, size := range map[string]int{"tiles": 256, "data": 257} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", "/v1/"+route+"/"+path+".webp", nil))
			if w.Code != 200 || w.Header().Get("X-Forecast-Source") != source {
				t.Fatalf("%s: %d %v", path, w.Code, w.Header())
			}
			img, err := webp.DecodeTile(w.Body.Bytes())
			if err != nil || img.Rect.Dx() != size {
				t.Fatalf("%s invalid size or decode: %v", route, err)
			}
			if route == "data" && source == "regional" && (img.Pix[0] != 0 || img.Pix[3] != 255) {
				t.Fatal("clear sky lost")
			}
			req := httptest.NewRequest("GET", "/v1/"+route+"/"+path+".webp", nil)
			req.Header.Set("If-None-Match", w.Header().Get("ETag"))
			w = httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != 304 {
				t.Fatal(w.Code)
			}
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
			if err = os.Rename(filepath.Join(dir, v.DataFile()), filepath.Join(dir, "grid-unavailable")); err != nil {
				t.Fatal(err)
			}
			if err = os.Rename(filepath.Join(dir, v.File), filepath.Join(dir, "unavailable")); err != nil {
				t.Fatal(err)
			}
		}
	}
	check("1782867600/6/37/24", "global")
}
