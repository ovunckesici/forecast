package pipeline

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"forecast/internal/domain"
	"forecast/internal/ingestion"
)

func TestPublicationFailure(t *testing.T) {
	if _, err := exec.LookPath("ncgen"); err != nil {
		t.Skip("ncgen missing")
	}
	dir := t.TempDir()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	cmd := exec.Command("ncgen", "-o", filepath.Join(dir, "example.grib"))
	cmd.Stdin = strings.NewReader(`netcdf cloud {
 dimensions: time=2; latitude=2; longitude=2;
 variables:
 int time(time); time:units="hours since 2026-07-01T00:00:00";
 double latitude(latitude); double longitude(longitude);
 double tcc(time,latitude,longitude); tcc:units="0-1";
 data: time=0,1; latitude=30,51; longitude=9,50; tcc=0,0,0,0,1,1,1,1;
 }`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	info, err := os.Stat(filepath.Join(dir, "example.grib"))
	if err != nil {
		t.Fatal(err)
	}
	c := domain.FileCandidate{Path: "example.grib", Size: info.Size(), ModifiedAt: info.ModTime()}
	src := os.DirFS(dir)
	format, err := ingestion.Inspect(t.Context(), src, c)
	if err != nil || !format.IsNetCDF() {
		t.Fatal(format, err)
	}
	fp, err := ingestion.NewFingerprinter(src)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPublisher(dir, Options{Workers: 2, Binary: "false"}, io.Discard, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err = p.Publish(ctx, fp, c, format); err == nil || !strings.Contains(err.Error(), "publish frame 0") {
		t.Fatal(err)
	}
	rows, err := p.catalog.Range(ctx, 0, 2000000000)
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) > 0 {
		t.Fatal(entries, err)
	}
	cancel()
	if err = p.Publish(ctx, fp, c, format); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSnapshotChecksum(t *testing.T) {
	data := []byte("abc")
	fp, err := ingestion.NewFingerprinter(fstest.MapFS{"x": &fstest.MapFile{Data: data}})
	if err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	f, err := fp.Copy(t.Context(), domain.FileCandidate{Path: "x", Size: 3}, &dst)
	if err != nil || !bytes.Equal(data, dst.Bytes()) || f.Checksum != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal(f, err)
	}
}
