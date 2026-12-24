package netcdf

import (
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNativeError(t *testing.T) {
	if got := nativeError("successful operation", 0); got != nil {
		t.Fatalf("nativeError(success) = %#v, want nil", got)
	}

	got := nativeError("nc_open", -33)
	if got == nil {
		t.Fatal("nativeError(failure) = nil, want NativeError")
	}
	if got.Operation != "nc_open" || got.Code != -33 || got.Message == "" {
		t.Errorf("NativeError = %#v, want operation nc_open, code -33, and message", got)
	}
	if want := "netcdf nc_open failed (code=-33): " + got.Message; got.Error() != want {
		t.Errorf("NativeError.Error() = %q, want %q", got.Error(), want)
	}
}

func TestLibraryVersion(t *testing.T) {
	if got := LibraryVersion(); strings.TrimSpace(got) == "" {
		t.Error("LibraryVersion() returned an empty string")
	}
}

func TestNativeOpen(t *testing.T) {
	path := filepath.Join("testdata", "classic.nc")
	id, err := nativeOpen(path)
	if err != nil {
		t.Fatalf("nativeOpen(%q) error = %v", path, err)
	}
	if id < 0 {
		t.Fatalf("nativeOpen() id = %d, want non-negative id", id)
	}
	if err := nativeClose(id); err != nil {
		t.Errorf("nativeClose() error = %v", err)
	}

	if id, err := nativeOpen("testdata/missing.nc"); id != 0 {
		t.Errorf("nativeOpen(missing) id = %d, want 0", id)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_open" || nativeErr.Code == 0 || nativeErr.Message == "" {
			t.Errorf("nativeOpen(missing) error = %v, want nc_open NativeError", err)
		}
	}
	if id, err := nativeOpen("bad\x00path.nc"); id != 0 || err == nil || !strings.Contains(err.Error(), "contains null byte") {
		t.Errorf("nativeOpen(null path) = (%d, %v), want null-byte error", id, err)
	}
}

func TestNativeClose(t *testing.T) {
	id, err := nativeOpen(filepath.Join("testdata", "netcdf4.nc"))
	if err != nil {
		t.Fatalf("nativeOpen() error = %v", err)
	}
	if err := nativeClose(id); err != nil {
		t.Fatalf("nativeClose(valid id) error = %v, want nil", err)
	}

	err = nativeClose(-1)
	var nativeErr *NativeError
	if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_close" || nativeErr.Code == 0 || nativeErr.Message == "" {
		t.Errorf("nativeClose(invalid id) error = %v, want nc_close NativeError", err)
	}
}

func TestNativeDimensionQueries(t *testing.T) {
	id, err := nativeOpen(filepath.Join("testdata", "classic.nc"))
	if err != nil {
		t.Fatalf("nativeOpen() error = %v", err)
	}
	defer nativeClose(id)

	if got, err := nativeDimensionCount(id); err != nil || got != 3 {
		t.Errorf("nativeDimensionCount() = (%d, %v), want (3, nil)", got, err)
	}
	for name, want := range map[string]int{"time": 2, "lat": 2, "lon": 3} {
		if got, err := nativeDimensionLength(id, name); err != nil || got != want {
			t.Errorf("nativeDimensionLength(%q) = (%d, %v), want (%d, nil)", name, got, err, want)
		}
	}

	if got, err := nativeDimensionLength(id, "not-a-dimension"); got != 0 {
		t.Errorf("nativeDimensionLength(missing) = %d, want 0", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_dimid" || nativeErr.Code == 0 || nativeErr.Message == "" {
			t.Errorf("nativeDimensionLength(missing) error = %v, want nc_inq_dimid NativeError", err)
		}
	}
	if got, err := nativeDimensionLength(id, "lat\x00ignored"); got != 0 || err == nil || !strings.Contains(err.Error(), "contains null byte") {
		t.Errorf("nativeDimensionLength(null name) = (%d, %v), want null-byte error", got, err)
	}
	if got, err := nativeDimensionCount(-1); got != 0 {
		t.Errorf("nativeDimensionCount(invalid id) = %d, want 0", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_ndims" || nativeErr.Code == 0 {
			t.Errorf("nativeDimensionCount(invalid id) error = %v, want nc_inq_ndims NativeError", err)
		}
	}
	if got, err := nativeDimensionLength(-1, "lat"); got != 0 {
		t.Errorf("nativeDimensionLength(invalid id) = %d, want 0", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_dimid" || nativeErr.Code == 0 {
			t.Errorf("nativeDimensionLength(invalid id) error = %v, want nc_inq_dimid NativeError", err)
		}
	}
}

func TestNativeVariableQueries(t *testing.T) {
	id, err := nativeOpen(filepath.Join("testdata", "metadata.nc"))
	if err != nil {
		t.Fatalf("nativeOpen() error = %v", err)
	}
	defer nativeClose(id)

	if got, err := nativeVariableCount(id); err != nil || got != 16 {
		t.Fatalf("nativeVariableCount() = (%d, %v), want (16, nil)", got, err)
	}
	for name, want := range map[string]int{"byte_coord": 0, "float_coord": 3, "scalar": 15} {
		if got, err := nativeVariableID(id, name); err != nil || got != want {
			t.Errorf("nativeVariableID(%q) = (%d, %v), want (%d, nil)", name, got, err, want)
		}
	}

	byID, err := nativeVariableByID(id, 3)
	want := Variable{
		ID:         3,
		Name:       "float_coord",
		DataType:   "float",
		Dimensions: []Dimension{{Name: "x", Length: 3}},
		Units:      "degrees_east",
		LongName:   "longitude",
	}
	if err != nil || !reflect.DeepEqual(byID, want) {
		t.Errorf("nativeVariableByID(3) = (%#v, %v), want (%#v, nil)", byID, err, want)
	}

	byName, err := nativeVariableByName(id, "float_coord")
	if err != nil || !reflect.DeepEqual(byName, want) {
		t.Errorf("nativeVariableByName(float_coord) = (%#v, %v), want (%#v, nil)", byName, err, want)
	}
}

func TestNativeVariableQueryErrors(t *testing.T) {
	id, err := nativeOpen(filepath.Join("testdata", "metadata.nc"))
	if err != nil {
		t.Fatalf("nativeOpen() error = %v", err)
	}
	defer nativeClose(id)

	if got, err := nativeVariableID(id, "missing"); got != 0 {
		t.Errorf("nativeVariableID(missing) = %d, want 0", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_varid" || nativeErr.Code == 0 || nativeErr.Message == "" {
			t.Errorf("nativeVariableID(missing) error = %v, want nc_inq_varid NativeError", err)
		}
	}
	if got, err := nativeVariableID(id, "byte_coord\x00ignored"); got != 0 || err == nil || !strings.Contains(err.Error(), "contains null byte") {
		t.Errorf("nativeVariableID(null name) = (%d, %v), want null-byte error", got, err)
	}
	if got, err := nativeVariableCount(-1); got != 0 {
		t.Errorf("nativeVariableCount(invalid id) = %d, want 0", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_nvars" || nativeErr.Code == 0 {
			t.Errorf("nativeVariableCount(invalid id) error = %v, want nc_inq_nvars NativeError", err)
		}
	}
	if got, err := nativeVariableByID(id, -1); !reflect.DeepEqual(got, Variable{}) {
		t.Errorf("nativeVariableByID(invalid id) = %#v, want zero Variable", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_var" || nativeErr.Code == 0 {
			t.Errorf("nativeVariableByID(invalid id) error = %v, want nc_inq_var NativeError", err)
		}
	}
	if got, err := nativeVariableByName(id, "missing"); !reflect.DeepEqual(got, Variable{}) {
		t.Errorf("nativeVariableByName(missing) = %#v, want zero Variable", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_varid" || !strings.Contains(err.Error(), "resolve variable") {
			t.Errorf("nativeVariableByName(missing) error = %v, want wrapped nc_inq_varid NativeError", err)
		}
	}
}

func TestNativeReadCoordinate(t *testing.T) {
	id, err := nativeOpen(filepath.Join("testdata", "metadata.nc"))
	if err != nil {
		t.Fatalf("nativeOpen() error = %v", err)
	}
	defer nativeClose(id)

	variableID, err := nativeVariableID(id, "double_coord")
	if err != nil {
		t.Fatalf("nativeVariableID(double_coord) error = %v", err)
	}
	if got, err := nativeReadCoordinate(id, variableID, 3); err != nil || !reflect.DeepEqual(got, []float64{1.125, 2.25, 3.375}) {
		t.Errorf("nativeReadCoordinate(full) = (%v, %v), want ([1.125 2.25 3.375], nil)", got, err)
	}
	if got, err := nativeReadCoordinate(id, variableID, 2); err != nil || !reflect.DeepEqual(got, []float64{1.125, 2.25}) {
		t.Errorf("nativeReadCoordinate(prefix) = (%v, %v), want ([1.125 2.25], nil)", got, err)
	}
	if got, err := nativeReadCoordinate(id, variableID, 4); got != nil {
		t.Errorf("nativeReadCoordinate(too long) values = %v, want nil", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_get_vara_double" || nativeErr.Code == 0 {
			t.Errorf("nativeReadCoordinate(too long) error = %v, want nc_get_vara_double NativeError", err)
		}
	}

	charID, err := nativeVariableID(id, "text_coord")
	if err != nil {
		t.Fatalf("nativeVariableID(text_coord) error = %v", err)
	}
	if got, err := nativeReadCoordinate(id, charID, 3); got != nil {
		t.Errorf("nativeReadCoordinate(char) values = %v, want nil", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_get_vara_double" {
			t.Errorf("nativeReadCoordinate(char) error = %v, want nc_get_vara_double NativeError", err)
		}
	}

	classicID, err := nativeOpen(filepath.Join("testdata", "classic.nc"))
	if err != nil {
		t.Fatalf("nativeOpen(classic) error = %v", err)
	}
	defer nativeClose(classicID)
	if got, err := nativeReadCoordinate(classicID, 1, 2); err != nil || !reflect.DeepEqual(got, []float64{10, 20}) {
		t.Errorf("nativeReadCoordinate(classic) = (%v, %v), want ([10 20], nil)", got, err)
	}
}

func TestNativeReadFrame(t *testing.T) {
	id, err := nativeOpen(filepath.Join("testdata", "frames.nc"))
	if err != nil {
		t.Fatalf("nativeOpen() error = %v", err)
	}
	defer nativeClose(id)

	variableID, err := nativeVariableID(id, "temperature")
	if err != nil {
		t.Fatalf("nativeVariableID(temperature) error = %v", err)
	}
	tests := []struct {
		name      string
		timeIndex int
		width     int
		height    int
		want      []float32
	}{
		{name: "first frame", timeIndex: 0, width: 3, height: 2, want: []float32{1, 2, 3, 4, 5, 6}},
		{name: "second frame", timeIndex: 1, width: 3, height: 2, want: []float32{7, 8, 9, 10, 11, 12}},
		{name: "partial frame prefix", timeIndex: 0, width: 2, height: 1, want: []float32{1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := nativeReadFrame(id, variableID, tt.timeIndex, tt.width, tt.height)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("nativeReadFrame() = (%v, %v), want (%v, nil)", got, err, tt.want)
			}
		})
	}

	precisionID, err := nativeVariableID(id, "precision")
	if err != nil {
		t.Fatalf("nativeVariableID(precision) error = %v", err)
	}
	got, err := nativeReadFrame(id, precisionID, 0, 3, 2)
	want := []float32{1, 1.000000238418579, math.MaxFloat32, -1, -1.000000238418579, -math.MaxFloat32}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("nativeReadFrame(precision) = (%v, %v), want (%v, nil)", got, err, want)
	}
}

func TestNativeReadFrameErrors(t *testing.T) {
	id, err := nativeOpen(filepath.Join("testdata", "frames.nc"))
	if err != nil {
		t.Fatalf("nativeOpen() error = %v", err)
	}
	defer nativeClose(id)

	variableID, err := nativeVariableID(id, "temperature")
	if err != nil {
		t.Fatalf("nativeVariableID(temperature) error = %v", err)
	}
	maxInt := int(^uint(0) >> 1)
	tests := []struct {
		name       string
		datasetID  int
		variableID int
		timeIndex  int
		width      int
		height     int
		wantText   string
	}{
		{name: "negative time index", datasetID: id, variableID: variableID, timeIndex: -1, width: 1, height: 1, wantText: "negative time index"},
		{name: "zero width", datasetID: id, variableID: variableID, width: 0, height: 1, wantText: "invalid frame dimensions"},
		{name: "negative height", datasetID: id, variableID: variableID, width: 1, height: -1, wantText: "invalid frame dimensions"},
		{name: "dimension multiplication overflow", datasetID: id, variableID: variableID, width: 2, height: maxInt/2 + 1, wantText: "frame dimensions overflow"},
		{name: "buffer size overflow", datasetID: id, variableID: variableID, width: maxInt/4 + 1, height: 1, wantText: "frame buffer size overflow"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := nativeReadFrame(tt.datasetID, tt.variableID, tt.timeIndex, tt.width, tt.height)
			if got != nil || err == nil || !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("nativeReadFrame() = (%v, %v), want nil and error containing %q", got, err, tt.wantText)
			}
		})
	}

	for _, tt := range []struct {
		name       string
		datasetID  int
		variableID int
		operation  string
	}{
		{name: "invalid dataset id", datasetID: -1, variableID: variableID, operation: "nc_inq_varndims"},
		{name: "invalid variable id", datasetID: id, variableID: -1, operation: "nc_inq_varndims"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := nativeReadFrame(tt.datasetID, tt.variableID, 0, 3, 2)
			if got != nil {
				t.Errorf("nativeReadFrame() values = %v, want nil", got)
			}
			var nativeErr *NativeError
			if !errors.As(err, &nativeErr) || nativeErr.Operation != tt.operation || nativeErr.Code == 0 {
				t.Errorf("nativeReadFrame() error = %v, want %s NativeError", err, tt.operation)
			}
		})
	}

	for _, variableName := range []string{"scalar", "latitude"} {
		t.Run("invalid rank "+variableName, func(t *testing.T) {
			invalidID, err := nativeVariableID(id, variableName)
			if err != nil {
				t.Fatalf("nativeVariableID(%q) error = %v", variableName, err)
			}
			if got, err := nativeReadFrame(id, invalidID, 0, 1, 1); got != nil || err == nil || !strings.Contains(err.Error(), "frame variable must have exactly 3 dimensions") {
				t.Errorf("nativeReadFrame(%q) = (%v, %v), want rank error", variableName, got, err)
			}
		})
	}

	for _, tt := range []struct {
		name      string
		timeIndex int
		width     int
		height    int
	}{
		{name: "time index beyond dimension", timeIndex: 2, width: 3, height: 2},
		{name: "width beyond dimension", timeIndex: 0, width: 4, height: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := nativeReadFrame(id, variableID, tt.timeIndex, tt.width, tt.height)
			if got != nil {
				t.Errorf("nativeReadFrame() values = %v, want nil", got)
			}
			var nativeErr *NativeError
			if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_get_vara_float" || nativeErr.Code == 0 {
				t.Errorf("nativeReadFrame() error = %v, want nc_get_vara_float NativeError", err)
			}
		})
	}
}

func TestNativeReadCoordinateErrors(t *testing.T) {
	id, err := nativeOpen(filepath.Join("testdata", "metadata.nc"))
	if err != nil {
		t.Fatalf("nativeOpen() error = %v", err)
	}
	defer nativeClose(id)

	for _, length := range []int{0, -1} {
		if got, err := nativeReadCoordinate(id, 3, length); got != nil || err == nil || !strings.Contains(err.Error(), "coordinate length must be positive") {
			t.Errorf("nativeReadCoordinate(length=%d) = (%v, %v), want positive-length error", length, got, err)
		}
	}
	if got, err := nativeReadCoordinate(id, 15, 1); got != nil || err == nil || !strings.Contains(err.Error(), "must have one dimension") {
		t.Errorf("nativeReadCoordinate(scalar) = (%v, %v), want rank error", got, err)
	}
	if got, err := nativeReadCoordinate(-1, 3, 1); got != nil {
		t.Errorf("nativeReadCoordinate(invalid dataset) values = %v, want nil", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_varndims" || nativeErr.Code == 0 {
			t.Errorf("nativeReadCoordinate(invalid dataset) error = %v, want nc_inq_varndims NativeError", err)
		}
	}
	if got, err := nativeReadCoordinate(id, -1, 1); got != nil {
		t.Errorf("nativeReadCoordinate(invalid variable) values = %v, want nil", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_varndims" || nativeErr.Code == 0 {
			t.Errorf("nativeReadCoordinate(invalid variable) error = %v, want nc_inq_varndims NativeError", err)
		}
	}
	classicID, err := nativeOpen(filepath.Join("testdata", "classic.nc"))
	if err != nil {
		t.Fatalf("nativeOpen(classic) error = %v", err)
	}
	defer nativeClose(classicID)
	if got, err := nativeReadCoordinate(classicID, 3, 1); got != nil || err == nil || !strings.Contains(err.Error(), "must have one dimension") {
		t.Errorf("nativeReadCoordinate(3D) = (%v, %v), want rank error", got, err)
	}
}
