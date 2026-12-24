package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPyramidArchives(t *testing.T) {
	for _, format := range []string{"mbtiles", "pmtiles"} {
		t.Run(format, func(t *testing.T) {
			prepareCommandTest(t)
			path := filepath.Join(t.TempDir(), "out."+format)
			args := []string{"pyramid", "-i", commandFixturePath(t, "render.nc"), "-o", path, "--format", format, "--max-zoom", "0"}
			magic := "SQLite format 3"
			if format == "pmtiles" {
				tool, err := exec.LookPath("go-pmtiles")
				if err != nil {
					t.Skip("go-pmtiles missing from PATH")
				}
				args = append(args, "--pmtiles-binary", tool)
				magic = "PMTiles\x03"
			}
			if _, _, err := executeForecastCommand(t, args...); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil || !bytes.HasPrefix(data, []byte(magic)) {
				t.Fatalf("invalid archive: %v", err)
			}
			if _, _, err := executeForecastCommand(t, args...); err == nil {
				t.Fatal("existing output overwritten")
			}
		})
	}
}
