package ingestion

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"forecast/internal/config"
	"forecast/internal/domain"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		fsys    fs.FS
		config  config.IngestionConfig
		wantErr string
	}{
		{
			name:    "nil filesystem",
			config:  config.IngestionConfig{Extensions: []string{".grib"}},
			wantErr: "scanner filesystem is required",
		},
		{
			name:    "follow symlinks",
			fsys:    fstest.MapFS{},
			config:  config.IngestionConfig{FollowSymlinks: true, Extensions: []string{".grib"}},
			wantErr: "follow symlinks not yet supported",
		},
		{
			name:    "empty extensions",
			fsys:    fstest.MapFS{},
			config:  config.IngestionConfig{},
			wantErr: "scanner extensions are required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scanner, err := NewScanner(tt.fsys, tt.config)
			if scanner != nil {
				t.Errorf("New() scanner = %v, want nil", scanner)
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("New() error = %v, want %q", err, tt.wantErr)
			}
		})
	}

	t.Run("valid config", func(t *testing.T) {
		fsys := fstest.MapFS{}
		scanner, err := NewScanner(fsys, config.IngestionConfig{
			Recursive:  true,
			Extensions: []string{".grib", ".NC"},
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if scanner == nil {
			t.Fatal("New() scanner = nil, want non-nil")
		}
		if scanner.fsys == nil || !scanner.recursive {
			t.Errorf("New() scanner filesystem nil = %t, recursive = %t; want non-nil filesystem and recursive=true", scanner.fsys == nil, scanner.recursive)
		}
		if _, ok := scanner.extensions[".nc"]; !ok {
			t.Errorf("extensions = %v, want lower-case .nc", scanner.extensions)
		}
	})
}

func TestScan(t *testing.T) {
	modifiedAt := time.Date(2025, time.January, 2, 3, 4, 5, 6, time.FixedZone("test", 2*60*60))
	fsys := fstest.MapFS{
		"model.GRIB2":         {Data: []byte("root-model"), ModTime: modifiedAt},
		"ignore.txt":          {Data: []byte("not a model")},
		"nested/inner.Nc4":    {Data: []byte("nested-model")},
		"nested/ignore.grb":   {Data: []byte("extension not enabled")},
		"nested/deep/last.nc": {Data: []byte("deep-model")},
		"link.grib":           {Mode: fs.ModeSymlink | 0o777, Data: []byte("target")},
		"pipe.grib":           {Mode: fs.ModeNamedPipe | 0o600, Data: []byte("not regular")},
	}

	tests := []struct {
		name      string
		recursive bool
		want      []domain.FileCandidate
	}{
		{
			name:      "recursive scan matches case-insensitive extensions and skips non-regular entries",
			recursive: true,
			want: []domain.FileCandidate{
				{Path: "model.GRIB2", Name: "model.GRIB2", Extension: ".grib2", Size: int64(len("root-model")), ModifiedAt: modifiedAt.UTC()},
				{Path: "nested/deep/last.nc", Name: "last.nc", Extension: ".nc", Size: int64(len("deep-model")), ModifiedAt: time.Time{}},
				{Path: "nested/inner.Nc4", Name: "inner.Nc4", Extension: ".nc4", Size: int64(len("nested-model")), ModifiedAt: time.Time{}},
			},
		},
		{
			name:      "non-recursive scan only visits root files",
			recursive: false,
			want: []domain.FileCandidate{
				{Path: "model.GRIB2", Name: "model.GRIB2", Extension: ".grib2", Size: int64(len("root-model")), ModifiedAt: modifiedAt.UTC()},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scanner := newTestScanner(t, fsys, tt.recursive, ".grib2", ".nc", ".nc4")
			got, err := scanner.Scan(context.Background())
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Scan() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestScanEmptyResults(t *testing.T) {
	tests := []struct {
		name string
		fsys fs.FS
	}{
		{name: "empty filesystem", fsys: fstest.MapFS{}},
		{name: "no matching files", fsys: fstest.MapFS{"readme.txt": {Data: []byte("text")}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scanner := newTestScanner(t, tt.fsys, true, ".grib")
			got, err := scanner.Scan(context.Background())
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if len(got) != 0 {
				t.Errorf("Scan() = %#v, want no candidates", got)
			}
		})
	}
}

func TestScanReadDirErrors(t *testing.T) {
	readErr := errors.New("read directory failed")
	tests := []struct {
		name     string
		readErrs map[string]error
		wantPath string
	}{
		{name: "root directory", readErrs: map[string]error{".": readErr}, wantPath: `walk dir: "."`},
		{name: "nested directory", readErrs: map[string]error{"nested": readErr}, wantPath: `walk dir: "nested"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := fstest.MapFS{
				"root.grib":       {Data: []byte("root")},
				"nested/child.nc": {Data: []byte("child")},
			}
			fsys := &scannerTestFS{FS: base, readDirErrs: tt.readErrs}
			scanner := newTestScanner(t, fsys, true, ".grib", ".nc")
			got, err := scanner.Scan(context.Background())
			if !errors.Is(err, readErr) {
				t.Fatalf("Scan() error = %v, want wrapped %v", err, readErr)
			}
			if !strings.Contains(err.Error(), tt.wantPath) || !strings.Contains(err.Error(), "scan filesystem") {
				t.Errorf("Scan() error = %q, want path %q and scan context", err, tt.wantPath)
			}
			if got != nil {
				t.Errorf("Scan() candidates = %#v, want nil on error", got)
			}
		})
	}
}

func TestScanInfoErrors(t *testing.T) {
	t.Run("missing file is skipped", func(t *testing.T) {
		base := fstest.MapFS{"gone.grib": {Data: []byte("gone")}}
		fsys := &scannerTestFS{
			FS:         base,
			infoErrors: map[string]error{"gone.grib": fs.ErrNotExist},
		}
		scanner := newTestScanner(t, fsys, true, ".grib")
		got, err := scanner.Scan(context.Background())
		if err != nil {
			t.Fatalf("Scan() error = %v", err)
		}
		if len(got) != 0 {
			t.Errorf("Scan() = %#v, want no candidates", got)
		}
	})

	t.Run("other info error is returned", func(t *testing.T) {
		infoErr := errors.New("metadata unavailable")
		base := fstest.MapFS{"broken.grib": {Data: []byte("broken")}}
		fsys := &scannerTestFS{
			FS:         base,
			infoErrors: map[string]error{"broken.grib": infoErr},
		}
		scanner := newTestScanner(t, fsys, true, ".grib")
		got, err := scanner.Scan(context.Background())
		if !errors.Is(err, infoErr) {
			t.Fatalf("Scan() error = %v, want wrapped %v", err, infoErr)
		}
		if !strings.Contains(err.Error(), `read file info "broken.grib"`) {
			t.Errorf("Scan() error = %q, want file info context", err)
		}
		if got != nil {
			t.Errorf("Scan() candidates = %#v, want nil on error", got)
		}
	})
}

func TestScanContextCancellation(t *testing.T) {
	t.Run("already cancelled", func(t *testing.T) {
		scanner := newTestScanner(t, fstest.MapFS{"model.grib": {Data: []byte("model")}}, true, ".grib")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		got, err := scanner.Scan(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Scan() error = %v, want context.Canceled", err)
		}
		if got != nil {
			t.Errorf("Scan() candidates = %#v, want nil on error", got)
		}
	})

	t.Run("cancelled while walking", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		fsys := &scannerTestFS{
			FS: fstest.MapFS{
				"model.grib": {Data: []byte("model")},
			},
			onReadDir: func(name string) {
				if name == "." {
					cancel()
				}
			},
		}
		scanner := newTestScanner(t, fsys, true, ".grib")

		got, err := scanner.Scan(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Scan() error = %v, want context.Canceled", err)
		}
		if got != nil {
			t.Errorf("Scan() candidates = %#v, want nil on error", got)
		}
	})
}

func newTestScanner(t *testing.T, fsys fs.FS, recursive bool, extensions ...string) *Scanner {
	t.Helper()
	scanner, err := NewScanner(fsys, config.IngestionConfig{
		Recursive:  recursive,
		Extensions: extensions,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return scanner
}

type scannerTestFS struct {
	fs.FS
	readDirErrs map[string]error
	infoErrors  map[string]error
	onReadDir   func(string)
}

func (f *scannerTestFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if f.onReadDir != nil {
		f.onReadDir(name)
	}
	if err := f.readDirErrs[name]; err != nil {
		return nil, err
	}

	entries, err := fs.ReadDir(f.FS, name)
	if err != nil {
		return nil, err
	}

	for i, entry := range entries {
		entryPath := entry.Name()
		if name != "." {
			entryPath = path.Join(name, entryPath)
		}
		if infoErr := f.infoErrors[entryPath]; infoErr != nil {
			entries[i] = scannerTestDirEntry{DirEntry: entry, err: infoErr}
		}
	}

	return entries, nil
}

type scannerTestDirEntry struct {
	fs.DirEntry
	err error
}

func (e scannerTestDirEntry) Info() (fs.FileInfo, error) {
	if e.err != nil {
		return nil, e.err
	}
	return e.DirEntry.Info()
}
