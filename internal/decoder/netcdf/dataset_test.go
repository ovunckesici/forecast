package netcdf

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestOpen(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		wantErr string
	}{
		{name: "classic dataset", path: filepath.Join("testdata", "classic.nc")},
		{name: "netcdf4 dataset", path: filepath.Join("testdata", "netcdf4.nc")},
		{name: "empty path", path: "", wantErr: "netcdf dataset path is required"},
		{name: "whitespace path", path: " \t\n", wantErr: "netcdf dataset path is required"},
		{name: "null byte path", path: "model\x00.nc", wantErr: "contains null byte"},
		{name: "missing file", path: filepath.Join("testdata", "missing.nc"), wantErr: "open dataset"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataset, err := Open(tt.path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Open(%q) error = %v, want text %q", tt.path, err, tt.wantErr)
				}
				if dataset != nil {
					t.Errorf("Open(%q) dataset = %#v, want nil on error", tt.path, dataset)
				}
				if tt.name == "missing file" {
					var nativeErr *NativeError
					if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_open" {
						t.Errorf("Open() error = %v, want wrapped nc_open NativeError", err)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("Open(%q) error = %v", tt.path, err)
			}
			if dataset == nil {
				t.Fatal("Open() returned nil dataset")
			}
			if got := dataset.Path(); got != tt.path {
				t.Errorf("Path() = %q, want %q", got, tt.path)
			}
			if err := dataset.Close(); err != nil {
				t.Errorf("Close() error = %v", err)
			}
		})
	}
}

func TestDatasetDimensions(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantDims   int
		wantLength map[string]int
	}{
		{
			name:       "classic",
			path:       filepath.Join("testdata", "classic.nc"),
			wantDims:   3,
			wantLength: map[string]int{"time": 2, "lat": 2, "lon": 3},
		},
		{
			name:       "netcdf4",
			path:       filepath.Join("testdata", "netcdf4.nc"),
			wantDims:   3,
			wantLength: map[string]int{"time": 2, "lat": 2, "lon": 3},
		},
		{
			name:     "no dimensions",
			path:     filepath.Join("testdata", "no_dimensions.nc"),
			wantDims: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataset, err := Open(tt.path)
			if err != nil {
				t.Fatalf("Open() error = %v", err)
			}
			defer dataset.Close()

			if got, err := dataset.DimensionCount(); err != nil || got != tt.wantDims {
				t.Errorf("DimensionCount() = (%d, %v), want (%d, nil)", got, err, tt.wantDims)
			}
			for name, want := range tt.wantLength {
				got, err := dataset.DimensionLength(name)
				if err != nil || got != want {
					t.Errorf("DimensionLength(%q) = (%d, %v), want (%d, nil)", name, got, err, want)
				}
			}
		})
	}
}

func TestDatasetDimensionErrors(t *testing.T) {
	dataset, err := Open(filepath.Join("testdata", "classic.nc"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer dataset.Close()

	for _, name := range []string{"", " \t\n"} {
		if got, err := dataset.DimensionLength(name); got != 0 || err == nil || err.Error() != "dimension name is required" {
			t.Errorf("DimensionLength(%q) = (%d, %v), want required-name error", name, got, err)
		}
	}
	if got, err := dataset.DimensionLength("lat\x00ignored"); got != 0 || err == nil || !strings.Contains(err.Error(), "contains null byte") {
		t.Errorf("DimensionLength(null name) = (%d, %v), want null-byte error", got, err)
	}
	if got, err := dataset.DimensionLength("missing"); got != 0 {
		t.Errorf("DimensionLength(missing) = %d, want 0", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_dimid" || nativeErr.Code == 0 || nativeErr.Message == "" {
			t.Errorf("DimensionLength(missing) error = %v, want wrapped nc_inq_dimid NativeError", err)
		}
	}
}

func TestDatasetDimensionCountNativeError(t *testing.T) {
	dataset := &Dataset{id: -1, path: "invalid-id.nc"}
	if got, err := dataset.DimensionCount(); got != 0 {
		t.Errorf("DimensionCount() = %d, want 0", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_ndims" {
			t.Errorf("DimensionCount() error = %v, want wrapped nc_inq_ndims NativeError", err)
		}
	}
}

func TestDatasetCloseAndClosedOperations(t *testing.T) {
	path := filepath.Join("testdata", "classic.nc")
	dataset, err := Open(path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if got := dataset.Path(); got != path {
		t.Errorf("Path() = %q, want %q", got, path)
	}
	if err := dataset.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}
	if err := dataset.Close(); err != nil {
		t.Errorf("second Close() error = %v, want nil", err)
	}
	if got, err := dataset.DimensionCount(); got != 0 || !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("DimensionCount() after Close = (%d, %v), want ErrDatasetClosed", got, err)
	}
	if got, err := dataset.DimensionLength("lat"); got != 0 || !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("DimensionLength() after Close = (%d, %v), want ErrDatasetClosed", got, err)
	}
	if got, err := dataset.DimensionLength(" \t"); got != 0 || !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("DimensionLength(blank) after Close = (%d, %v), want ErrDatasetClosed", got, err)
	}
}

func TestDatasetCloseFailureKeepsDatasetOpen(t *testing.T) {
	dataset := &Dataset{id: -1, path: "invalid-id.nc"}
	err := dataset.Close()
	var nativeErr *NativeError
	if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_close" || nativeErr.Code == 0 || nativeErr.Message == "" {
		t.Fatalf("Close() error = %v, want nc_close NativeError", err)
	}
	if dataset.closed {
		t.Error("dataset marked closed after native close failed")
	}
	if err := dataset.Close(); err == nil {
		t.Error("second Close() unexpectedly succeeded for invalid native id")
	}
}

func TestDatasetConcurrentDimensionCountAndClose(t *testing.T) {
	dataset, err := Open(filepath.Join("testdata", "classic.nc"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	const readers = 8
	const iterations = 32
	start := make(chan struct{})
	results := make(chan error, readers*iterations+1)
	var wg sync.WaitGroup
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < iterations; j++ {
				count, err := dataset.DimensionCount()
				if err == nil && count != 3 {
					results <- fmt.Errorf("DimensionCount() = %d, want 3", count)
					continue
				}
				if err != nil && !errors.Is(err, ErrDatasetClosed) {
					results <- fmt.Errorf("DimensionCount() error = %w, want ErrDatasetClosed or nil", err)
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		results <- dataset.Close()
	}()
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Error(err)
		}
	}
	if _, err := dataset.DimensionCount(); !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("DimensionCount() after concurrent Close = %v, want ErrDatasetClosed", err)
	}
}

func TestDatasetReadFrameIndependentOpenDatasets(t *testing.T) {
	path := filepath.Join("testdata", "frames.nc")
	first, err := Open(path)
	if err != nil {
		t.Fatalf("Open(first) error = %v", err)
	}
	defer first.Close()

	second, err := Open(path)
	if err != nil {
		t.Fatalf("Open(second) error = %v", err)
	}
	defer second.Close()

	if err := first.Close(); err != nil {
		t.Fatalf("first.Close() error = %v", err)
	}
	if got, err := first.ReadFrame("temperature", 0); got != nil || !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("first.ReadFrame() after Close = (%#v, %v), want ErrDatasetClosed", got, err)
	}
	if got, err := second.ReadFrame("temperature", 1); err != nil || got == nil || len(got.Values) != 6 || got.Values[0] != 7 || got.Values[5] != 12 {
		t.Errorf("second.ReadFrame() after first Close = (%#v, %v), want independent second frame", got, err)
	}
}
