package ingestion

import (
	"bytes"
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

func TestNewValidator(t *testing.T) {
	if validator, err := NewValidator(nil); validator != nil || err == nil || err.Error() != "nil filesystem" {
		t.Fatalf("NewValidator(nil) = (%#v, %v), want (nil, nil filesystem)", validator, err)
	}

	validator, err := NewValidator(fstest.MapFS{})
	if err != nil {
		t.Fatalf("NewValidator() error = %v", err)
	}
	if validator == nil || validator.fsys == nil {
		t.Errorf("NewValidator() = %#v, want validator with non-nil filesystem", validator)
	}
}

func TestValidateMinimumSize(t *testing.T) {
	tests := []struct {
		name    string
		format  domain.SourceFormat
		minimum int64
	}{
		{name: "GRIB1", format: domain.FormatGRIB1, minimum: 12},
		{name: "GRIB2", format: domain.FormatGRIB2, minimum: 20},
		{name: "NetCDF3", format: domain.FormatNetCDF3, minimum: 8},
		{name: "NetCDF4", format: domain.FormatNetCDF4, minimum: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, size := range []int64{tt.minimum - 1, tt.minimum, tt.minimum + 1} {
				t.Run("size "+strconv.FormatInt(size, 10), func(t *testing.T) {
					err := validateMinimumSize(size, tt.format)
					if size < tt.minimum {
						if !errors.Is(err, ErrIncompleteSource) {
							t.Fatalf("validateMinimumSize(%d, %q) error = %v, want ErrIncompleteSource", size, tt.format, err)
						}
						if !strings.Contains(err.Error(), "minimum=") {
							t.Errorf("error = %q, want minimum detail", err)
						}
					} else if err != nil {
						t.Errorf("validateMinimumSize(%d, %q) error = %v, want nil", size, tt.format, err)
					}
				})
			}
		})
	}

	for _, size := range []int64{-1, 0} {
		if err := validateMinimumSize(size, domain.FormatGRIB1); !errors.Is(err, ErrIncompleteSource) {
			t.Errorf("validateMinimumSize(%d, GRIB1) error = %v, want ErrIncompleteSource", size, err)
		}
	}

	for _, format := range []domain.SourceFormat{domain.FormatUnknown, "unsupported"} {
		t.Run("unsupported "+string(format), func(t *testing.T) {
			if err := validateMinimumSize(100, format); !errors.Is(err, ErrUnsupportedValidationFormat) {
				t.Errorf("validateMinimumSize(100, %q) error = %v, want ErrUnsupportedValidationFormat", format, err)
			}
		})
	}
}

func TestValidateGRIBTrailer(t *testing.T) {
	validData := []byte("GRIBpayload7777")
	paddedData := []byte("GRIBpayload7777\x00\x00\x00")
	windowData := make([]byte, gribTailWindow+904)
	copy(windowData[windowDataSizeOffset(windowData):], []byte("7777"))
	windowStartData := make([]byte, gribTailWindow)
	copy(windowStartData, []byte("7777"))
	outsideWindowData := make([]byte, gribTailWindow+904)
	copy(outsideWindowData[900:], []byte("7777"))

	tests := []struct {
		name       string
		data       []byte
		readerN    int
		readerErr  error
		want       int64
		wantErr    error
		wantOffset int64
		wantLength int
	}{
		{name: "marker without padding", data: validData, wantOffset: 0, wantLength: len(validData)},
		{name: "marker and zero padding", data: paddedData, want: 3, wantOffset: 0, wantLength: len(paddedData)},
		{name: "minimum trailer length", data: []byte("7777"), wantOffset: 0, wantLength: 4},
		{name: "full window starts at calculated offset", data: windowData, wantOffset: 904, wantLength: int(gribTailWindow)},
		{name: "marker at tail window boundary", data: windowStartData, want: gribTailWindow - 4, wantOffset: 0, wantLength: int(gribTailWindow)},
		{name: "marker outside tail window", data: outsideWindowData, wantOffset: 904, wantLength: int(gribTailWindow), wantErr: ErrInvalidGRIBTrailer},
		{name: "missing marker", data: []byte("GRIBpayload0000"), wantErr: ErrInvalidGRIBTrailer},
		{name: "marker followed by non-zero byte", data: []byte("7777x"), wantErr: ErrInvalidGRIBTrailer},
		{name: "short source", data: []byte("777"), wantErr: ErrIncompleteSource},
		{name: "short read with EOF", data: validData, readerN: len(validData) - 1, readerErr: io.EOF, wantErr: ErrIncompleteSource},
		{name: "short read without error", data: validData, readerN: len(validData) - 1, wantErr: ErrIncompleteSource},
		{name: "read failure", data: validData, readerErr: io.ErrClosedPipe, wantErr: io.ErrClosedPipe},
		{name: "full read with EOF", data: validData, readerErr: io.EOF, wantOffset: 0, wantLength: len(validData)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := &validatorTestReaderAt{data: tt.data, maxRead: tt.readerN, err: tt.readerErr}
			got, err := validateGRIBTrailer(reader, int64(len(tt.data)))
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("validateGRIBTrailer() error = %v, want %v", err, tt.wantErr)
				}
				if got != 0 {
					t.Errorf("validateGRIBTrailer() padding = %d, want 0 on error", got)
				}
			} else if err != nil || got != tt.want {
				t.Errorf("validateGRIBTrailer() = (%d, %v), want (%d, nil)", got, err, tt.want)
			}

			if len(tt.data) >= len("7777") {
				if reader.calls != 1 {
					t.Errorf("ReadAt calls = %d, want 1", reader.calls)
				}
				if tt.wantLength > 0 && (reader.offset != tt.wantOffset || reader.length != tt.wantLength) {
					t.Errorf("ReadAt(offset=%d, length=%d), want offset=%d length=%d", reader.offset, reader.length, tt.wantOffset, tt.wantLength)
				}
			} else if reader.calls != 0 {
				t.Errorf("ReadAt calls = %d for undersized source, want 0", reader.calls)
			}
		})
	}
}

func TestValidatorValidate(t *testing.T) {
	grib1 := []byte("GRIBdata7777")
	grib2Padded := []byte("GRIB2payload12347777\x00\x00")
	netCDF := []byte("CDF-data")
	tests := []struct {
		name            string
		data            []byte
		format          domain.SourceFormat
		want            domain.ValidationResult
		wantErr         error
		configure       func(*validatorTestFS, *domain.FileCandidate, context.CancelFunc)
		cancelDuringRun bool
	}{
		{
			name:   "GRIB1 structural validation",
			data:   grib1,
			format: domain.FormatGRIB1,
			want:   domain.ValidationResult{Format: domain.FormatGRIB1, Level: domain.ValidationLevelStructural, Size: int64(len(grib1))},
		},
		{
			name:   "GRIB2 with zero padding",
			data:   grib2Padded,
			format: domain.FormatGRIB2,
			want:   domain.ValidationResult{Format: domain.FormatGRIB2, Level: domain.ValidationLevelStructural, Size: int64(len(grib2Padded)), PaddingBytes: 2},
		},
		{
			name:   "NetCDF3 does not require random access",
			data:   netCDF,
			format: domain.FormatNetCDF3,
			want:   domain.ValidationResult{Format: domain.FormatNetCDF3, Level: domain.ValidationLevelStructural, Size: int64(len(netCDF))},
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, _ context.CancelFunc) {
				fsys.noRandomAccess = true
			},
		},
		{
			name:   "NetCDF4 does not require random access",
			data:   netCDF,
			format: domain.FormatNetCDF4,
			want:   domain.ValidationResult{Format: domain.FormatNetCDF4, Level: domain.ValidationLevelStructural, Size: int64(len(netCDF))},
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, _ context.CancelFunc) {
				fsys.noRandomAccess = true
			},
		},
		{
			name:    "GRIB requires random access",
			data:    grib1,
			format:  domain.FormatGRIB1,
			wantErr: ErrRandomAccessRequired,
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, _ context.CancelFunc) {
				fsys.noRandomAccess = true
			},
		},
		{
			name:    "open error is wrapped",
			data:    netCDF,
			format:  domain.FormatNetCDF3,
			wantErr: fs.ErrPermission,
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, _ context.CancelFunc) {
				fsys.openErr = fs.ErrPermission
			},
		},
		{
			name:    "opened file stat error is wrapped",
			data:    netCDF,
			format:  domain.FormatNetCDF3,
			wantErr: io.ErrUnexpectedEOF,
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, _ context.CancelFunc) {
				fsys.fileStatErr = io.ErrUnexpectedEOF
			},
		},
		{
			name:    "candidate metadata mismatch",
			data:    netCDF,
			format:  domain.FormatNetCDF3,
			wantErr: ErrSourceChanged,
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, _ context.CancelFunc) {
				fsys.fileInfo = validatorTestInfo{name: "model.data", size: int64(len(netCDF) + 1), modifiedAt: validatorTestModTime, mode: 0o644}
			},
		},
		{
			name:    "invalid GRIB trailer",
			data:    []byte("GRIBdata0000"),
			format:  domain.FormatGRIB1,
			wantErr: ErrInvalidGRIBTrailer,
		},
		{
			name:    "source disappears during validation",
			data:    grib1,
			format:  domain.FormatGRIB1,
			wantErr: fs.ErrNotExist,
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, _ context.CancelFunc) {
				fsys.onReadAt = func() { fsys.pathStatErr = fs.ErrNotExist }
			},
		},
		{
			name:    "source changes during validation",
			data:    netCDF,
			format:  domain.FormatNetCDF3,
			wantErr: ErrSourceChanged,
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, _ context.CancelFunc) {
				fsys.currentInfo = validatorTestInfo{name: "model.data", size: int64(len(netCDF) + 1), modifiedAt: validatorTestModTime, mode: 0o644}
			},
		},
		{
			name:            "context cancelled during trailer read",
			data:            grib1,
			format:          domain.FormatGRIB1,
			wantErr:         context.Canceled,
			cancelDuringRun: true,
			configure: func(fsys *validatorTestFS, _ *domain.FileCandidate, cancel context.CancelFunc) {
				fsys.onReadAt = cancel
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys, candidate := newValidatorTestFS(tt.data)
			ctx := context.Background()
			cancel := func() {}
			if tt.cancelDuringRun {
				ctx, cancel = context.WithCancel(ctx)
			}
			defer cancel()
			if tt.configure != nil {
				tt.configure(fsys, &candidate, cancel)
			}
			validator, err := NewValidator(fsys)
			if err != nil {
				t.Fatalf("NewValidator() error = %v", err)
			}

			got, err := validator.Validate(ctx, candidate, &domain.DetectionResult{Format: tt.format})
			if tt.wantErr != nil {
				if errors.Is(tt.wantErr, errDetectionRequired) {
					if err == nil || err.Error() != tt.wantErr.Error() {
						t.Fatalf("Validate() error = %v, want %q", err, tt.wantErr)
					}
				} else if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Validate() error = %v, want wrapped %v", err, tt.wantErr)
				}
				if got != (domain.ValidationResult{}) {
					t.Errorf("Validate() result = %#v, want zero result on error", got)
				}
				if !errors.Is(tt.wantErr, ErrRandomAccessRequired) && !errors.Is(tt.wantErr, context.Canceled) && !strings.Contains(err.Error(), candidate.Path) {
					t.Errorf("Validate() error = %q, want candidate path", err)
				}
			} else if err != nil || got != tt.want {
				t.Errorf("Validate() = (%#v, %v), want (%#v, nil)", got, err, tt.want)
			}

			if fsys.opened != nil && fsys.opened.closeCalls != 1 {
				t.Errorf("opened file close calls = %d, want 1", fsys.opened.closeCalls)
			}
			if fsys.openCalls != 1 && fsys.opened != nil {
				t.Errorf("opened file = %#v with %d Open calls", fsys.opened, fsys.openCalls)
			}
			if tt.cancelDuringRun && fsys.pathStatCalls != 0 {
				t.Errorf("path Stat calls after cancellation = %d, want 0", fsys.pathStatCalls)
			}
		})
	}
}

func TestValidatorValidatePreconditions(t *testing.T) {
	tests := []struct {
		name      string
		cancel    bool
		candidate domain.FileCandidate
		detection *domain.DetectionResult
		wantErr   error
	}{
		{name: "missing detection", candidate: domain.FileCandidate{Path: "model.data"}, wantErr: errDetectionRequired},
		{name: "unsupported format", candidate: domain.FileCandidate{Path: "model.data", Size: 100}, detection: &domain.DetectionResult{Format: "unsupported"}, wantErr: ErrUnsupportedValidationFormat},
		{name: "undersized source", candidate: domain.FileCandidate{Path: "model.data", Size: 7}, detection: &domain.DetectionResult{Format: domain.FormatNetCDF3}, wantErr: ErrIncompleteSource},
		{name: "pre-cancelled context", candidate: domain.FileCandidate{Path: "model.data"}, detection: &domain.DetectionResult{Format: domain.FormatNetCDF3}, cancel: true, wantErr: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys, _ := newValidatorTestFS([]byte("CDF-data"))
			validator, err := NewValidator(fsys)
			if err != nil {
				t.Fatalf("NewValidator() error = %v", err)
			}
			ctx := context.Background()
			if tt.cancel {
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}

			got, err := validator.Validate(ctx, tt.candidate, tt.detection)
			if errors.Is(tt.wantErr, errDetectionRequired) {
				if err == nil || err.Error() != tt.wantErr.Error() {
					t.Fatalf("Validate() error = %v, want %q", err, tt.wantErr)
				}
			} else if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Validate() error = %v, want %v", err, tt.wantErr)
			}
			if got != (domain.ValidationResult{}) {
				t.Errorf("Validate() result = %#v, want zero result", got)
			}
			if fsys.openCalls != 0 {
				t.Errorf("filesystem Open calls = %d, want 0 for precondition error", fsys.openCalls)
			}
		})
	}
}

var errDetectionRequired = errors.New("detection result is required")

const validatorTestPath = "model.data"

var validatorTestModTime = time.Date(2026, time.April, 5, 6, 7, 8, 0, time.UTC)

func newValidatorTestFS(data []byte) (*validatorTestFS, domain.FileCandidate) {
	base := fstest.MapFS{validatorTestPath: {Data: append([]byte(nil), data...), ModTime: validatorTestModTime}}
	info, _ := fs.Stat(base, validatorTestPath)
	return &validatorTestFS{MapFS: base}, domain.FileCandidate{
		Path:       validatorTestPath,
		Name:       validatorTestPath,
		Extension:  ".data",
		Size:       info.Size(),
		ModifiedAt: info.ModTime(),
	}
}

type validatorTestFS struct {
	fstest.MapFS
	openErr        error
	fileStatErr    error
	pathStatErr    error
	fileInfo       fs.FileInfo
	currentInfo    fs.FileInfo
	noRandomAccess bool
	onReadAt       func()
	openCalls      int
	pathStatCalls  int
	opened         *validatorTestFileState
}

func (f *validatorTestFS) Open(name string) (fs.File, error) {
	f.openCalls++
	if f.openErr != nil {
		return nil, f.openErr
	}
	file, err := f.MapFS.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	entry := f.MapFS[name]
	f.opened = &validatorTestFileState{
		file:         file,
		data:         append([]byte(nil), entry.Data...),
		info:         info,
		infoErr:      f.fileStatErr,
		infoOverride: f.fileInfo,
		readAtHook:   f.onReadAt,
	}
	if f.noRandomAccess {
		return &validatorTestSequentialFile{state: f.opened}, nil
	}
	return &validatorTestRandomFile{state: f.opened}, nil
}

func (f *validatorTestFS) Stat(name string) (fs.FileInfo, error) {
	f.pathStatCalls++
	if f.pathStatErr != nil {
		return nil, f.pathStatErr
	}
	if f.currentInfo != nil {
		return f.currentInfo, nil
	}
	return fs.Stat(f.MapFS, name)
}

type validatorTestFileState struct {
	file         fs.File
	data         []byte
	info         fs.FileInfo
	infoErr      error
	infoOverride fs.FileInfo
	readAtHook   func()
	closeCalls   int
	readAtCalls  int
}

func (f *validatorTestFileState) Stat() (fs.FileInfo, error) {
	if f.infoErr != nil {
		return nil, f.infoErr
	}
	if f.infoOverride != nil {
		return f.infoOverride, nil
	}
	return f.info, nil
}

func (f *validatorTestFileState) Read(p []byte) (int, error) { return f.file.Read(p) }

func (f *validatorTestFileState) Close() error {
	f.closeCalls++
	return f.file.Close()
}

type validatorTestRandomFile struct {
	state *validatorTestFileState
}

func (f *validatorTestRandomFile) Stat() (fs.FileInfo, error) { return f.state.Stat() }
func (f *validatorTestRandomFile) Read(p []byte) (int, error) { return f.state.Read(p) }
func (f *validatorTestRandomFile) Close() error               { return f.state.Close() }
func (f *validatorTestRandomFile) ReadAt(p []byte, off int64) (int, error) {
	f.state.readAtCalls++
	if f.state.readAtHook != nil {
		f.state.readAtHook()
	}
	return bytes.NewReader(f.state.data).ReadAt(p, off)
}

type validatorTestSequentialFile struct {
	state *validatorTestFileState
}

func (f *validatorTestSequentialFile) Stat() (fs.FileInfo, error) { return f.state.Stat() }
func (f *validatorTestSequentialFile) Read(p []byte) (int, error) { return f.state.Read(p) }
func (f *validatorTestSequentialFile) Close() error               { return f.state.Close() }

type validatorTestInfo struct {
	name       string
	size       int64
	modifiedAt time.Time
	mode       fs.FileMode
}

func (i validatorTestInfo) Name() string       { return i.name }
func (i validatorTestInfo) Size() int64        { return i.size }
func (i validatorTestInfo) Mode() fs.FileMode  { return i.mode }
func (i validatorTestInfo) ModTime() time.Time { return i.modifiedAt }
func (i validatorTestInfo) IsDir() bool        { return i.mode.IsDir() }
func (i validatorTestInfo) Sys() any           { return nil }

type validatorTestReaderAt struct {
	data    []byte
	maxRead int
	err     error
	calls   int
	offset  int64
	length  int
}

func (r *validatorTestReaderAt) ReadAt(p []byte, off int64) (int, error) {
	r.calls++
	r.offset = off
	r.length = len(p)
	if r.err != nil && !errors.Is(r.err, io.EOF) {
		return 0, r.err
	}
	if r.maxRead > 0 && len(p) > r.maxRead {
		p = p[:r.maxRead]
	}
	n, err := bytes.NewReader(r.data).ReadAt(p, off)
	if r.err != nil {
		return n, r.err
	}
	return n, err
}

func windowDataSizeOffset(data []byte) int {
	return len(data) - 4
}
