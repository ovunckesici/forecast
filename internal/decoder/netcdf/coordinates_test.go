package netcdf

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDatasetReadCoordinate(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "metadata.nc")

	tests := []struct {
		name string
		want []float64
	}{
		{name: "byte_coord", want: []float64{-2, 0, 2}},
		{name: "short_coord", want: []float64{-200, 0, 200}},
		{name: "int_coord", want: []float64{-20000, 0, 20000}},
		{name: "float_coord", want: []float64{1.25, 2.5, 3.75}},
		{name: "double_coord", want: []float64{1.125, 2.25, 3.375}},
		{name: "ubyte_coord", want: []float64{1, 2, 3}},
		{name: "ushort_coord", want: []float64{100, 200, 300}},
		{name: "uint_coord", want: []float64{1000, 2000, 3000}},
		{name: "int64_coord", want: []float64{10000, 20000, 30000}},
		{name: "uint64_coord", want: []float64{100000, 200000, 300000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dataset.ReadCoordinate(tt.name)
			if err != nil {
				t.Fatalf("ReadCoordinate(%q) error = %v", tt.name, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ReadCoordinate(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}

	classic := openNetCDFTestDataset(t, "classic.nc")
	if got, err := classic.ReadCoordinate("lat"); err != nil || !reflect.DeepEqual(got, []float64{10, 20}) {
		t.Errorf("classic ReadCoordinate(lat) = (%v, %v), want ([10 20], nil)", got, err)
	}
}

func TestDatasetReadCoordinateErrors(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "metadata.nc")

	for _, name := range []string{"", " \t\n"} {
		if got, err := dataset.ReadCoordinate(name); got != nil || err == nil || err.Error() != "coordinate name is required" {
			t.Errorf("ReadCoordinate(%q) = (%v, %v), want required-name error", name, got, err)
		}
	}
	for _, name := range []string{"scalar"} {
		if got, err := dataset.ReadCoordinate(name); got != nil || err == nil || !strings.Contains(err.Error(), "must have exactly one dimension") {
			t.Errorf("ReadCoordinate(%q) = (%v, %v), want rank error", name, got, err)
		}
	}
	classic := openNetCDFTestDataset(t, "classic.nc")
	if got, err := classic.ReadCoordinate("temperature"); got != nil || err == nil || !strings.Contains(err.Error(), "must have exactly one dimension") {
		t.Errorf("classic ReadCoordinate(temperature) = (%v, %v), want rank error", got, err)
	}
	if got, err := dataset.ReadCoordinate("text_coord"); got != nil {
		t.Errorf("ReadCoordinate(text_coord) values = %v, want nil on unsupported text type", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_get_vara_double" {
			t.Errorf("ReadCoordinate(text_coord) error = %v, want wrapped nc_get_vara_double NativeError", err)
		}
	}
	if got, err := dataset.ReadCoordinate("empty_coord"); got != nil || err == nil || !strings.Contains(err.Error(), "coordinate length must be positive") {
		t.Errorf("ReadCoordinate(empty_coord) = (%v, %v), want empty-coordinate error", got, err)
	}
	if got, err := dataset.ReadCoordinate("missing"); got != nil {
		t.Errorf("ReadCoordinate(missing) values = %v, want nil", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_varid" {
			t.Errorf("ReadCoordinate(missing) error = %v, want wrapped nc_inq_varid NativeError", err)
		}
	}

	if got, err := dataset.ReadCoordinate("int_coord"); err != nil || !reflect.DeepEqual(got, []float64{-20000, 0, 20000}) {
		t.Errorf("ReadCoordinate(int_coord) before close = (%v, %v)", got, err)
	}
	if err := dataset.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got, err := dataset.ReadCoordinate(""); got != nil || !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("ReadCoordinate(blank) after close = (%v, %v), want ErrDatasetClosed", got, err)
	}
}

func openNetCDFTestDataset(t *testing.T, name string) *Dataset {
	t.Helper()
	path := "testdata/" + name
	dataset, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%q) error = %v", path, err)
	}
	t.Cleanup(func() {
		if err := dataset.Close(); err != nil {
			t.Errorf("Close(%q) error = %v", path, err)
		}
	})
	return dataset
}
