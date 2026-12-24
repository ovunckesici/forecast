package ingestion

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"forecast/internal/domain"
)

func TestNewDetector(t *testing.T) {
	if detector, err := NewDetector(nil); detector != nil || err == nil || err.Error() != "fsys cannot be nil" {
		t.Fatalf("NewDetector(nil) = (%#v, %v), want (nil, fsys cannot be nil)", detector, err)
	}

	fsys := fstest.MapFS{}
	detector, err := NewDetector(fsys)
	if err != nil {
		t.Fatalf("NewDetector() error = %v", err)
	}
	if detector == nil || detector.fsys == nil {
		t.Errorf("NewDetector() = %#v, want detector with non-nil filesystem", detector)
	}
}

func TestDetectHeader(t *testing.T) {
	tests := []struct {
		name    string
		header  []byte
		want    domain.DetectionResult
		wantErr error
	}{
		{name: "GRIB edition 1", header: []byte{'G', 'R', 'I', 'B', 0, 0, 0, 1}, want: domain.DetectionResult{Format: domain.FormatGRIB1, Signature: "GRIB1"}},
		{name: "GRIB edition 2", header: []byte{'G', 'R', 'I', 'B', 0, 0, 0, 2}, want: domain.DetectionResult{Format: domain.FormatGRIB2, Signature: "GRIB2"}},
		{name: "NetCDF classic", header: []byte{'C', 'D', 'F', 1, 0, 0, 0, 0}, want: domain.DetectionResult{Format: domain.FormatNetCDF3, Signature: "CDF-1"}},
		{name: "NetCDF 64-bit offset", header: []byte{'C', 'D', 'F', 2, 0, 0, 0, 0}, want: domain.DetectionResult{Format: domain.FormatNetCDF3, Signature: "CDF-2"}},
		{name: "NetCDF 64-bit data", header: []byte{'C', 'D', 'F', 5, 0, 0, 0, 0}, want: domain.DetectionResult{Format: domain.FormatNetCDF3, Signature: "CDF-5"}},
		{name: "HDF5", header: []byte{0x89, 'H', 'D', 'F', 0x0D, 0x0A, 0x1A, 0x0A}, want: domain.DetectionResult{Format: domain.FormatNetCDF4, Signature: "HDF5"}},
		{name: "unknown signature", header: []byte("XXXXXXXX"), wantErr: ErrUnknownFormat},
		{name: "unsupported GRIB edition", header: []byte{'G', 'R', 'I', 'B', 0, 0, 0, 3}, wantErr: ErrUnsupportedGRIBEdition},
		{name: "unsupported NetCDF version", header: []byte{'C', 'D', 'F', 3, 0, 0, 0, 0}, wantErr: ErrUnsupportedNetCDFVersion},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := detectHeader(tt.header)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("detectHeader() error = %v, want %v", err, tt.wantErr)
				}
				if got == nil || *got != (domain.DetectionResult{}) {
					t.Errorf("detectHeader() result = %#v, want empty result", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("detectHeader() error = %v", err)
			}
			if got == nil || *got != tt.want {
				t.Errorf("detectHeader() = %#v, want %#v", got, tt.want)
			}
		})
	}

	for size := 0; size < headerSize; size++ {
		t.Run("incomplete header length "+strconv.Itoa(size), func(t *testing.T) {
			got, err := detectHeader(make([]byte, size))
			if !errors.Is(err, ErrIncompleteHeader) {
				t.Fatalf("detectHeader() error = %v, want ErrIncompleteHeader", err)
			}
			if got == nil || *got != (domain.DetectionResult{}) {
				t.Errorf("detectHeader() result = %#v, want empty result", got)
			}
		})
	}
}

func TestDetectGRIB(t *testing.T) {
	tests := []struct {
		edition byte
		want    domain.DetectionResult
		wantErr error
	}{
		{edition: 1, want: domain.DetectionResult{Format: domain.FormatGRIB1, Signature: "GRIB1"}},
		{edition: 2, want: domain.DetectionResult{Format: domain.FormatGRIB2, Signature: "GRIB2"}},
		{edition: 0, wantErr: ErrUnsupportedGRIBEdition},
		{edition: 3, wantErr: ErrUnsupportedGRIBEdition},
		{edition: 255, wantErr: ErrUnsupportedGRIBEdition},
	}

	for _, tt := range tests {
		t.Run("edition "+strconv.Itoa(int(tt.edition)), func(t *testing.T) {
			got, err := detectGRIB(tt.edition)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("detectGRIB() error = %v, want %v", err, tt.wantErr)
				}
				if got == nil || *got != (domain.DetectionResult{}) {
					t.Errorf("detectGRIB() result = %#v, want empty result", got)
				}
				return
			}
			if err != nil || got == nil || *got != tt.want {
				t.Errorf("detectGRIB() = (%#v, %v), want (%#v, nil)", got, err, tt.want)
			}
		})
	}
}

func TestDetectNetCDF(t *testing.T) {
	tests := []struct {
		version byte
		want    domain.DetectionResult
		wantErr error
	}{
		{version: 1, want: domain.DetectionResult{Format: domain.FormatNetCDF3, Signature: "CDF-1"}},
		{version: 2, want: domain.DetectionResult{Format: domain.FormatNetCDF3, Signature: "CDF-2"}},
		{version: 5, want: domain.DetectionResult{Format: domain.FormatNetCDF3, Signature: "CDF-5"}},
		{version: 0, wantErr: ErrUnsupportedNetCDFVersion},
		{version: 3, wantErr: ErrUnsupportedNetCDFVersion},
		{version: 255, wantErr: ErrUnsupportedNetCDFVersion},
	}

	for _, tt := range tests {
		t.Run("version "+strconv.Itoa(int(tt.version)), func(t *testing.T) {
			got, err := detectNetCDF(tt.version)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("detectNetCDF() error = %v, want %v", err, tt.wantErr)
				}
				if got == nil || *got != (domain.DetectionResult{}) {
					t.Errorf("detectNetCDF() result = %#v, want empty result", got)
				}
				return
			}
			if err != nil || got == nil || *got != tt.want {
				t.Errorf("detectNetCDF() = (%#v, %v), want (%#v, nil)", got, err, tt.want)
			}
		})
	}
}

func TestVerifyCandidate(t *testing.T) {
	modifiedAt := time.Date(2026, time.March, 4, 5, 6, 7, 8, time.UTC)
	info := detectorTestInfo{name: "model.grib", size: 8, modifiedAt: modifiedAt, mode: 0o644}
	candidate := domain.FileCandidate{Path: "model.grib", Size: 8, ModifiedAt: modifiedAt}

	tests := []struct {
		name      string
		candidate domain.FileCandidate
		info      fs.FileInfo
		wantErr   bool
	}{
		{name: "matching metadata", candidate: candidate, info: info},
		{name: "equivalent time zone", candidate: domain.FileCandidate{Path: candidate.Path, Size: candidate.Size, ModifiedAt: modifiedAt.In(time.FixedZone("offset", 3*60*60))}, info: info},
		{name: "wrong size", candidate: domain.FileCandidate{Path: candidate.Path, Size: candidate.Size + 1, ModifiedAt: modifiedAt}, info: info, wantErr: true},
		{name: "wrong modification time", candidate: domain.FileCandidate{Path: candidate.Path, Size: candidate.Size, ModifiedAt: modifiedAt.Add(time.Second)}, info: info, wantErr: true},
		{name: "directory", candidate: candidate, info: detectorTestInfo{name: "model.grib", size: 8, modifiedAt: modifiedAt, mode: fs.ModeDir | 0o755}, wantErr: true},
		{name: "symlink", candidate: candidate, info: detectorTestInfo{name: "model.grib", size: 8, modifiedAt: modifiedAt, mode: fs.ModeSymlink | 0o777}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := verifyCandidate(tt.candidate, tt.info)
			if tt.wantErr {
				if !errors.Is(err, ErrSourceChanged) {
					t.Fatalf("verifyCandidate() error = %v, want ErrSourceChanged", err)
				}
				if !strings.Contains(err.Error(), tt.candidate.Path) {
					t.Errorf("verifyCandidate() error = %q, want candidate path", err)
				}
			} else if err != nil {
				t.Errorf("verifyCandidate() error = %v, want nil", err)
			}
		})
	}
}

func TestDetectorDetect(t *testing.T) {
	modifiedAt := time.Date(2026, time.June, 7, 8, 9, 10, 0, time.UTC)
	tests := []struct {
		name       string
		data       []byte
		want       domain.DetectionResult
		wantErr    error
		configure  func(*detectorTestFS, *domain.FileCandidate)
		checkState func(*testing.T, *detectorTestFS)
	}{
		{
			name: "GRIB detected regardless of extension and reads only header",
			data: append([]byte{'G', 'R', 'I', 'B', 0, 0, 0, 2}, []byte("payload beyond header")...),
			want: domain.DetectionResult{Format: domain.FormatGRIB2, Signature: "GRIB2"},
			checkState: func(t *testing.T, fsys *detectorTestFS) {
				if fsys.opened.readBytes != headerSize {
					t.Errorf("bytes read = %d, want exactly %d", fsys.opened.readBytes, headerSize)
				}
			},
		},
		{
			name: "header assembled from partial reads",
			data: []byte{'G', 'R', 'I', 'B', 0, 0, 0, 1},
			want: domain.DetectionResult{Format: domain.FormatGRIB1, Signature: "GRIB1"},
			configure: func(fsys *detectorTestFS, _ *domain.FileCandidate) {
				fsys.maxRead = 2
			},
			checkState: func(t *testing.T, fsys *detectorTestFS) {
				if fsys.opened.readCalls != 4 {
					t.Errorf("Read calls = %d, want 4 partial reads", fsys.opened.readCalls)
				}
			},
		},
		{name: "NetCDF 3", data: []byte{'C', 'D', 'F', 5, 0, 0, 0, 0}, want: domain.DetectionResult{Format: domain.FormatNetCDF3, Signature: "CDF-5"}},
		{name: "NetCDF 4 HDF5", data: []byte{0x89, 'H', 'D', 'F', 0x0D, 0x0A, 0x1A, 0x0A}, want: domain.DetectionResult{Format: domain.FormatNetCDF4, Signature: "HDF5"}},
		{name: "empty file", data: nil, wantErr: ErrIncompleteHeader},
		{name: "short file", data: []byte("CDF"), wantErr: ErrIncompleteHeader},
		{name: "unknown header", data: []byte("12345678"), wantErr: ErrUnknownFormat},
		{
			name:    "open error is wrapped",
			data:    []byte("GRIBxxxx"),
			wantErr: fs.ErrPermission,
			configure: func(fsys *detectorTestFS, _ *domain.FileCandidate) {
				fsys.openErr = fs.ErrPermission
			},
		},
		{
			name:    "opened file stat error is wrapped",
			data:    []byte("GRIBxxxx"),
			wantErr: fs.ErrPermission,
			configure: func(fsys *detectorTestFS, _ *domain.FileCandidate) {
				fsys.fileStatErr = fs.ErrPermission
			},
		},
		{
			name:    "read error is wrapped",
			data:    []byte("GRIBxxxx"),
			wantErr: io.ErrClosedPipe,
			configure: func(fsys *detectorTestFS, _ *domain.FileCandidate) {
				fsys.readErr = io.ErrClosedPipe
			},
		},
		{
			name:    "source disappears after read",
			data:    []byte("GRIBxxxx"),
			wantErr: fs.ErrNotExist,
			configure: func(fsys *detectorTestFS, _ *domain.FileCandidate) {
				fsys.currentStatErr = fs.ErrNotExist
			},
		},
		{
			name:    "candidate changed before read",
			data:    []byte("GRIBxxxx"),
			wantErr: ErrSourceChanged,
			configure: func(_ *detectorTestFS, candidate *domain.FileCandidate) {
				candidate.Size++
			},
		},
		{
			name:    "file becomes non-regular before read",
			data:    []byte("GRIBxxxx"),
			wantErr: ErrSourceChanged,
			configure: func(fsys *detectorTestFS, _ *domain.FileCandidate) {
				fsys.fileInfo = detectorTestInfo{name: "model.data", size: 8, modifiedAt: modifiedAt, mode: fs.ModeDir | 0o755}
			},
		},
		{
			name:    "file changes after read",
			data:    []byte("GRIBxxxx"),
			wantErr: ErrSourceChanged,
			configure: func(fsys *detectorTestFS, _ *domain.FileCandidate) {
				fsys.currentInfo = detectorTestInfo{name: "model.data", size: 9, modifiedAt: modifiedAt, mode: 0o644}
			},
		},
		{
			name:    "file modification time changes after read",
			data:    []byte{'G', 'R', 'I', 'B', 0, 0, 0, 2},
			wantErr: ErrSourceChanged,
			configure: func(fsys *detectorTestFS, candidate *domain.FileCandidate) {
				fsys.onRead = func() {
					fsys.currentInfo = detectorTestInfo{
						name:       candidate.Path,
						size:       candidate.Size,
						modifiedAt: candidate.ModifiedAt.Add(time.Second),
						mode:       0o644,
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := fstest.MapFS{"model.data": {Data: tt.data, ModTime: modifiedAt}}
			fsys := &detectorTestFS{MapFS: base}
			info, err := fs.Stat(base, "model.data")
			if err != nil {
				t.Fatalf("fs.Stat() fixture error = %v", err)
			}
			candidate := domain.FileCandidate{Path: "model.data", Name: "model.data", Extension: ".data", Size: info.Size(), ModifiedAt: info.ModTime()}
			if tt.configure != nil {
				tt.configure(fsys, &candidate)
			}
			detector, err := NewDetector(fsys)
			if err != nil {
				t.Fatalf("NewDetector() error = %v", err)
			}

			got, err := detector.Detect(context.Background(), candidate)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Detect() error = %v, want wrapped %v", err, tt.wantErr)
				}
				if got == nil || *got != (domain.DetectionResult{}) {
					t.Errorf("Detect() result = %#v, want empty result on error", got)
				}
				if !strings.Contains(err.Error(), candidate.Path) {
					t.Errorf("Detect() error = %q, want candidate path", err)
				}
			} else {
				if err != nil {
					t.Fatalf("Detect() error = %v", err)
				}
				if got == nil || *got != tt.want {
					t.Errorf("Detect() = %#v, want %#v", got, tt.want)
				}
			}

			if fsys.opened != nil && fsys.opened.closeCalls != 1 {
				t.Errorf("opened file close calls = %d, want 1", fsys.opened.closeCalls)
			}
			if tt.checkState != nil {
				tt.checkState(t, fsys)
			}
		})
	}
}

func TestDetectorDetectCancellation(t *testing.T) {
	t.Run("already cancelled", func(t *testing.T) {
		fsys := &detectorTestFS{MapFS: fstest.MapFS{"model.data": {Data: []byte("GRIBxxxx")}}}
		detector, err := NewDetector(fsys)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		got, err := detector.Detect(ctx, domain.FileCandidate{Path: "model.data"})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Detect() error = %v, want context.Canceled", err)
		}
		if got == nil || *got != (domain.DetectionResult{}) {
			t.Errorf("Detect() result = %#v, want empty result", got)
		}
		if fsys.openCalls != 0 {
			t.Errorf("filesystem Open calls = %d, want 0 for pre-cancelled context", fsys.openCalls)
		}
	})

	t.Run("cancelled while reading", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		fsys := &detectorTestFS{MapFS: fstest.MapFS{"model.data": {Data: []byte("GRIBxxxx")}}}
		fsys.onRead = cancel
		detector, err := NewDetector(fsys)
		if err != nil {
			t.Fatal(err)
		}

		got, err := detector.Detect(ctx, detectorTestCandidate(t, fsys.MapFS, "model.data"))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Detect() error = %v, want context.Canceled", err)
		}
		if got == nil || *got != (domain.DetectionResult{}) {
			t.Errorf("Detect() result = %#v, want empty result", got)
		}
		if fsys.statCalls != 0 {
			t.Errorf("path Stat calls after read cancellation = %d, want 0", fsys.statCalls)
		}
		if fsys.opened == nil || fsys.opened.closeCalls != 1 {
			t.Errorf("opened file = %#v, want closed exactly once", fsys.opened)
		}
	})
}

func detectorTestCandidate(t *testing.T, fsys fs.FS, name string) domain.FileCandidate {
	t.Helper()
	info, err := fs.Stat(fsys, name)
	if err != nil {
		t.Fatalf("fs.Stat(%q) error = %v", name, err)
	}
	return domain.FileCandidate{Path: name, Name: name, Size: info.Size(), ModifiedAt: info.ModTime()}
}

type detectorTestFS struct {
	fstest.MapFS
	openErr        error
	fileStatErr    error
	readErr        error
	currentStatErr error
	fileInfo       fs.FileInfo
	currentInfo    fs.FileInfo
	onRead         func()
	maxRead        int
	openCalls      int
	statCalls      int
	opened         *detectorTestFile
}

func (f *detectorTestFS) Open(name string) (fs.File, error) {
	f.openCalls++
	if f.openErr != nil {
		return nil, f.openErr
	}
	file, err := f.MapFS.Open(name)
	if err != nil {
		return nil, err
	}
	f.opened = &detectorTestFile{
		File:    file,
		info:    f.fileInfo,
		statErr: f.fileStatErr,
		readErr: f.readErr,
		onRead:  f.onRead,
		maxRead: f.maxRead,
	}
	return f.opened, nil
}

func (f *detectorTestFS) Stat(name string) (fs.FileInfo, error) {
	f.statCalls++
	if f.currentStatErr != nil {
		return nil, f.currentStatErr
	}
	if f.currentInfo != nil {
		return f.currentInfo, nil
	}
	return fs.Stat(f.MapFS, name)
}

type detectorTestFile struct {
	fs.File
	info       fs.FileInfo
	statErr    error
	readErr    error
	onRead     func()
	maxRead    int
	readBytes  int
	readCalls  int
	closeCalls int
}

func (f *detectorTestFile) Stat() (fs.FileInfo, error) {
	if f.statErr != nil {
		return nil, f.statErr
	}
	if f.info != nil {
		return f.info, nil
	}
	return f.File.Stat()
}

func (f *detectorTestFile) Read(p []byte) (int, error) {
	f.readCalls++
	if f.onRead != nil {
		f.onRead()
	}
	if f.readErr != nil {
		return 0, f.readErr
	}
	if f.maxRead > 0 && len(p) > f.maxRead {
		p = p[:f.maxRead]
	}
	n, err := f.File.Read(p)
	f.readBytes += n
	return n, err
}

func (f *detectorTestFile) Close() error {
	f.closeCalls++
	return f.File.Close()
}

type detectorTestInfo struct {
	name       string
	size       int64
	modifiedAt time.Time
	mode       fs.FileMode
}

func (i detectorTestInfo) Name() string       { return i.name }
func (i detectorTestInfo) Size() int64        { return i.size }
func (i detectorTestInfo) Mode() fs.FileMode  { return i.mode }
func (i detectorTestInfo) ModTime() time.Time { return i.modifiedAt }
func (i detectorTestInfo) IsDir() bool        { return i.mode.IsDir() }
func (i detectorTestInfo) Sys() any           { return nil }
