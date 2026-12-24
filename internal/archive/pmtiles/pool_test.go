package pmtiles

import (
	"encoding/binary"
	"errors"
	"forecast/internal/tile"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// One root pointer, one leaf and a minimal payload.
func archive(t *testing.T, path string, last byte) {
	t.Helper()
	h := make([]byte, 127)
	copy(h, "PMTiles\x03")
	h[97], h[98], h[99] = 1, 1, 4
	for i, v := range map[int]uint64{8: 127, 16: 5, 40: 132, 48: 5, 56: 137, 64: 13} {
		binary.LittleEndian.PutUint64(h[i:], v)
	}
	data := append(h, 1, 0, 0, 5, 1, 1, 0, 1, 13, 1)
	data = append(data, "RIFF0000WEBP"...)
	if err := os.WriteFile(path, append(data, last), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestDirectoryReuse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	archive(t, path, 42)
	r := NewReader(1, 4096)
	defer r.Close()
	f, err := r.Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Release()
	read := func() {
		data, err := f.ReadTile(tile.XYZ{})
		if err != nil || data[12] != 42 {
			t.Fatal(data, err)
		}
	}
	read()
	// Corrupt only the on-disk directories while retaining this lease.
	w, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.WriteAt(make([]byte, 10), 127); err != nil {
		t.Fatal(err)
	}
	w.Close()
	read()
	if _, err = ReadTile(path, tile.XYZ{}); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
}
func TestPoolLifecycle(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	archive(t, a, 1)
	archive(t, b, 2)
	r := NewReader(1, 4096)
	acquire := func(path string) *File {
		f, err := r.Acquire(path)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := acquire(a)
	shared := acquire(a)
	if shared != f {
		t.Fatal("duplicate open")
	}
	shared.Release()
	done := make(chan error, 1)
	go func() {
		next, err := r.Acquire(b)
		if err == nil {
			next.Release()
		}
		done <- err
	}()
	if _, err := f.ReadTile(tile.XYZ{}); err != nil {
		t.Fatal(err)
	}
	f.Release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := f.file.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatal("eviction did not close file", err)
	}
	old := acquire(b)
	old.Release()
	if err := os.Rename(a, b); err != nil {
		t.Fatal(err)
	}
	fresh := acquire(b)
	if fresh.Generation() == old.Generation() {
		t.Fatal("replacement not detected")
	}
	go func() { done <- r.Close() }()
	if _, err := fresh.ReadTile(tile.XYZ{}); err != nil {
		t.Fatal(err)
	}
	fresh.Release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := r.Acquire(b); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}
func TestParallelReaders(t *testing.T) {
	dir := t.TempDir()
	paths := []string{"a", "b", "c"}
	for i, name := range paths {
		paths[i] = filepath.Join(dir, name)
		archive(t, paths[i], byte(i))
	}
	r := NewReader(2, 4096)
	defer r.Close()
	var wg sync.WaitGroup
	for i := range 120 {
		wg.Go(func() {
			k := i % 3
			f, err := r.Acquire(paths[k])
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Release()
			data, err := f.ReadTile(tile.XYZ{})
			if err != nil || data[12] != byte(k) {
				t.Error(data, err)
			}
		})
	}
	wg.Wait()
	if len(r.files) > 2 {
		t.Fatal("file budget exceeded")
	}
}
