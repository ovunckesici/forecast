package pmtiles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFailedVerification(t *testing.T) {
	dir := t.TempDir()
	tool := filepath.Join(dir, "tool")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\nif [ \"$1\" = convert ]; then echo bad > \"$3\"; else exit 1; fi\n"), 0700); err != nil {
		t.Fatal(err)
	}
	err := Convert(t.Context(), tool, "in.mbtiles", filepath.Join(dir, "out.pmtiles"))
	if err == nil || !strings.Contains(err.Error(), "verify") {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}
