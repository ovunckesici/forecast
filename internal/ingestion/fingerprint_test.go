package ingestion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"forecast/internal/domain"
)

func TestNewFingerprinter(t *testing.T) {
	if fingerprinter, err := NewFingerprinter(nil); fingerprinter != nil || err == nil || err.Error() != "fingerprinter filesystem is required" {
		t.Fatalf("NewFingerprinter(nil) = (%#v, %v), want (nil, filesystem error)", fingerprinter, err)
	}

	fingerprinter, err := NewFingerprinter(fstest.MapFS{})
	if err != nil {
		t.Fatalf("NewFingerprinter() error = %v", err)
	}
	if fingerprinter == nil || fingerprinter.fsys == nil {
		t.Errorf("NewFingerprinter() = %#v, want fingerprinter with non-nil filesystem", fingerprinter)
	}
}

func TestChecksumSHA256(t *testing.T) {
	largeData := bytes.Repeat([]byte("forecast-data-"), fingerprintBufferSize/14+2)
	largeSum := sha256.Sum256(largeData)
	readFailure := errors.New("reader failed")
	tests := []struct {
		name         string
		ctx          context.Context
		reader       io.Reader
		expectedSize int64
		want         string
		wantErr      error
		wantErrText  string
	}{
		{name: "empty input", reader: strings.NewReader(""), want: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{name: "known abc digest", reader: strings.NewReader("abc"), expectedSize: 3, want: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{name: "partial reads", reader: &fingerprintChunkReader{data: []byte("abc"), chunkSize: 1}, expectedSize: 3, want: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{name: "larger than buffer", reader: bytes.NewReader(largeData), expectedSize: int64(len(largeData)), want: hex.EncodeToString(largeSum[:])},
		{name: "bytes and EOF together", reader: &fingerprintFinalReadReader{data: []byte("abc")}, expectedSize: 3, want: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{name: "early EOF", reader: strings.NewReader("ab"), expectedSize: 3, wantErr: ErrSourceChanged},
		{name: "more bytes than expected", reader: strings.NewReader("abcd"), expectedSize: 3, wantErr: ErrSourceChanged},
		{name: "negative expected size", reader: strings.NewReader(""), expectedSize: -1, wantErrText: "negative source size"},
		{name: "wrapped read error", reader: &fingerprintErrorReader{err: fmt.Errorf("underlying: %w", readFailure)}, expectedSize: 1, wantErr: readFailure},
		{name: "reader makes no progress", reader: fingerprintNoProgressReader{}, expectedSize: 0, wantErr: io.ErrNoProgress},
		{name: "already cancelled", ctx: fingerprintCancelledContext(t), reader: strings.NewReader("abc"), expectedSize: 3, wantErr: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			got, err := checksumSHA256(ctx, tt.reader, tt.expectedSize)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("checksumSHA256() error = %v, want wrapped %v", err, tt.wantErr)
				}
			} else if tt.wantErrText != "" && (err == nil || err.Error() != tt.wantErrText) {
				t.Fatalf("checksumSHA256() error = %v, want %q", err, tt.wantErrText)
			}
			if tt.wantErr != nil || tt.wantErrText != "" {
				if got != "" {
					t.Errorf("checksumSHA256() checksum = %q, want empty on error", got)
				}
			} else if err != nil || got != tt.want {
				t.Errorf("checksumSHA256() = (%q, %v), want (%q, nil)", got, err, tt.want)
			}
		})
	}

	t.Run("cancelled while reading", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		reader := &fingerprintCancelReader{cancel: cancel}
		got, err := checksumSHA256(ctx, reader, 1)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("checksumSHA256() error = %v, want context.Canceled", err)
		}
		if got != "" {
			t.Errorf("checksumSHA256() checksum = %q, want empty on cancellation", got)
		}
		if reader.calls != 1 {
			t.Errorf("reader calls = %d, want 1", reader.calls)
		}
	})
}

func TestFingerprinterCompute(t *testing.T) {
	data := []byte("fingerprint me")
	sum := sha256.Sum256(data)
	want := domain.Fingerprint{Algorithm: domain.FingerprintSHA256, Checksum: hex.EncodeToString(sum[:]), Size: int64(len(data))}
	readError := errors.New("read failed")
	fileStatError := errors.New("file stat failed")
	pathStatError := errors.New("path stat failed")
	tests := []struct {
		name      string
		configure func(*fingerprintTestFS, *domain.FileCandidate)
		want      domain.Fingerprint
		wantErr   error
		preCancel bool
	}{
		{name: "valid fingerprint", want: want},
		{name: "open error", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) { fsys.openErr = fs.ErrPermission }, wantErr: fs.ErrPermission},
		{name: "initial file stat error", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) { fsys.fileStatErrors[1] = fileStatError }, wantErr: fileStatError},
		{name: "recheck file stat error", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) { fsys.fileStatErrors[2] = fileStatError }, wantErr: fileStatError},
		{name: "path recheck error", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) { fsys.pathStatErr = pathStatError }, wantErr: pathStatError},
		{name: "source disappears after hashing", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) {
			fsys.onRead = func() { fsys.pathStatErr = fs.ErrNotExist }
		}, wantErr: fs.ErrNotExist},
		{name: "candidate size mismatch", configure: func(_ *fingerprintTestFS, candidate *domain.FileCandidate) { candidate.Size++ }, wantErr: ErrSourceChanged},
		{name: "candidate modification time mismatch", configure: func(_ *fingerprintTestFS, candidate *domain.FileCandidate) {
			candidate.ModifiedAt = candidate.ModifiedAt.Add(time.Second)
		}, wantErr: ErrSourceChanged},
		{name: "non-regular initial file", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) {
			fsys.fileInfos[1] = fingerprintTestInfo{name: fingerprintTestPath, size: int64(len(data)), modifiedAt: fingerprintTestModTime, mode: fs.ModeDir | 0o755}
		}, wantErr: ErrSourceChanged},
		{name: "size changes after reading", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) {
			fsys.onRead = func() {
				fsys.fileInfos[2] = fingerprintTestInfo{name: fingerprintTestPath, size: int64(len(data) + 1), modifiedAt: fingerprintTestModTime, mode: 0o644}
			}
		}, wantErr: ErrSourceChanged},
		{name: "modification time changes after reading", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) {
			fsys.onRead = func() {
				fsys.pathInfo = fingerprintTestInfo{name: fingerprintTestPath, size: int64(len(data)), modifiedAt: fingerprintTestModTime.Add(time.Second), mode: 0o644}
			}
		}, wantErr: ErrSourceChanged},
		{name: "path becomes non-regular", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) {
			fsys.pathInfo = fingerprintTestInfo{name: fingerprintTestPath, size: int64(len(data)), modifiedAt: fingerprintTestModTime, mode: fs.ModeDir | 0o755}
		}, wantErr: ErrSourceChanged},
		{name: "read failure", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) { fsys.readErr = readError }, wantErr: readError},
		{name: "cancelled before open", preCancel: true, wantErr: context.Canceled},
		{name: "cancelled during read", configure: func(fsys *fingerprintTestFS, _ *domain.FileCandidate) { fsys.onRead = func() { fsys.cancelRead() } }, wantErr: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys, candidate := newFingerprintTestFS(data)
			if tt.configure != nil {
				tt.configure(fsys, &candidate)
			}
			fingerprinter, err := NewFingerprinter(fsys)
			if err != nil {
				t.Fatalf("NewFingerprinter() error = %v", err)
			}
			ctx := context.Background()
			var cancel context.CancelFunc
			if tt.preCancel || tt.name == "cancelled during read" {
				ctx, cancel = context.WithCancel(ctx)
				fsys.cancelRead = cancel
				if tt.preCancel {
					cancel()
				}
				defer cancel()
			}

			got, err := fingerprinter.Compute(ctx, candidate)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Compute() error = %v, want wrapped %v", err, tt.wantErr)
				}
				if got != (domain.Fingerprint{}) {
					t.Errorf("Compute() fingerprint = %#v, want zero fingerprint on error", got)
				}
			} else if err != nil || got != tt.want {
				t.Errorf("Compute() = (%#v, %v), want (%#v, nil)", got, err, tt.want)
			}

			if fsys.openCalls != expectedFingerprintOpenCalls(tt.preCancel) {
				t.Errorf("Open calls = %d, want %d", fsys.openCalls, expectedFingerprintOpenCalls(tt.preCancel))
			}
			if fsys.file != nil && fsys.file.closeCalls != 1 {
				t.Errorf("opened file Close calls = %d, want 1", fsys.file.closeCalls)
			}
			if fsys.file != nil && fsys.pathStatCalls != 1 && tt.wantErr == nil {
				t.Errorf("path Stat calls = %d, want 1", fsys.pathStatCalls)
			}
		})
	}
}

func expectedFingerprintOpenCalls(preCancel bool) int {
	if preCancel {
		return 0
	}
	return 1
}

const fingerprintTestPath = "model.bin"

var fingerprintTestModTime = time.Date(2026, time.April, 5, 6, 7, 8, 0, time.UTC)

func newFingerprintTestFS(data []byte) (*fingerprintTestFS, domain.FileCandidate) {
	info := fingerprintTestInfo{name: fingerprintTestPath, size: int64(len(data)), modifiedAt: fingerprintTestModTime, mode: 0o644}
	base := fstest.MapFS{fingerprintTestPath: {Data: append([]byte(nil), data...), ModTime: fingerprintTestModTime}}
	return &fingerprintTestFS{
		MapFS:          base,
		fileInfos:      map[int]fs.FileInfo{1: info, 2: info},
		fileStatErrors: make(map[int]error),
		pathInfo:       info,
		readData:       append([]byte(nil), data...),
	}, domain.FileCandidate{Path: fingerprintTestPath, Name: fingerprintTestPath, Extension: ".bin", Size: int64(len(data)), ModifiedAt: fingerprintTestModTime}
}

type fingerprintTestFS struct {
	fstest.MapFS
	openErr        error
	pathStatErr    error
	pathInfo       fs.FileInfo
	fileInfos      map[int]fs.FileInfo
	fileStatErrors map[int]error
	readData       []byte
	readErr        error
	onRead         func()
	openCalls      int
	pathStatCalls  int
	file           *fingerprintTestFile
	cancelRead     context.CancelFunc
}

func (f *fingerprintTestFS) Open(name string) (fs.File, error) {
	f.openCalls++
	if f.openErr != nil {
		return nil, f.openErr
	}
	if name != fingerprintTestPath {
		return nil, fs.ErrNotExist
	}
	f.file = &fingerprintTestFile{owner: f, reader: bytes.NewReader(f.readData)}
	return f.file, nil
}

func (f *fingerprintTestFS) Stat(name string) (fs.FileInfo, error) {
	f.pathStatCalls++
	if f.pathStatErr != nil {
		return nil, f.pathStatErr
	}
	if name != fingerprintTestPath {
		return nil, fs.ErrNotExist
	}
	return f.pathInfo, nil
}

type fingerprintTestFile struct {
	owner      *fingerprintTestFS
	reader     *bytes.Reader
	statCalls  int
	closeCalls int
}

func (f *fingerprintTestFile) Stat() (fs.FileInfo, error) {
	f.statCalls++
	if err := f.owner.fileStatErrors[f.statCalls]; err != nil {
		return nil, err
	}
	if info := f.owner.fileInfos[f.statCalls]; info != nil {
		return info, nil
	}
	return nil, fs.ErrNotExist
}

func (f *fingerprintTestFile) Read(p []byte) (int, error) {
	if f.owner.onRead != nil {
		hook := f.owner.onRead
		f.owner.onRead = nil
		hook()
	}
	if f.owner.readErr != nil {
		return 0, f.owner.readErr
	}
	return f.reader.Read(p)
}

func (f *fingerprintTestFile) Close() error {
	f.closeCalls++
	return nil
}

type fingerprintTestInfo struct {
	name       string
	size       int64
	modifiedAt time.Time
	mode       fs.FileMode
}

func (i fingerprintTestInfo) Name() string       { return i.name }
func (i fingerprintTestInfo) Size() int64        { return i.size }
func (i fingerprintTestInfo) Mode() fs.FileMode  { return i.mode }
func (i fingerprintTestInfo) ModTime() time.Time { return i.modifiedAt }
func (i fingerprintTestInfo) IsDir() bool        { return i.mode.IsDir() }
func (i fingerprintTestInfo) Sys() any           { return nil }

type fingerprintChunkReader struct {
	data      []byte
	chunkSize int
	offset    int
}

func (r *fingerprintChunkReader) Read(p []byte) (int, error) {
	if r.offset == len(r.data) {
		return 0, io.EOF
	}
	n := len(r.data) - r.offset
	if n > len(p) {
		n = len(p)
	}
	if n > r.chunkSize {
		n = r.chunkSize
	}
	copy(p, r.data[r.offset:r.offset+n])
	r.offset += n
	return n, nil
}

type fingerprintFinalReadReader struct {
	data []byte
	done bool
}

func (r *fingerprintFinalReadReader) Read(p []byte) (int, error) {
	if r.done {
		return 0, io.EOF
	}
	r.done = true
	return copy(p, r.data), io.EOF
}

type fingerprintErrorReader struct{ err error }

func (r fingerprintErrorReader) Read([]byte) (int, error) { return 0, r.err }

type fingerprintNoProgressReader struct{}

func (fingerprintNoProgressReader) Read([]byte) (int, error) { return 0, nil }

type fingerprintCancelReader struct {
	cancel context.CancelFunc
	calls  int
}

func (r *fingerprintCancelReader) Read(p []byte) (int, error) {
	r.calls++
	r.cancel()
	p[0] = 'x'
	return 1, nil
}

func fingerprintCancelledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}
