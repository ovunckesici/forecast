package netcdf

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestDatasetVariable(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "metadata.nc")
	tests := []struct {
		name string
		want Variable
	}{
		{
			name: "byte_coord",
			want: Variable{ID: 0, Name: "byte_coord", DataType: "byte", Dimensions: []Dimension{{Name: "x", Length: 3}}, Units: "byte-units"},
		},
		{
			name: "float_coord",
			want: Variable{ID: 3, Name: "float_coord", DataType: "float", Dimensions: []Dimension{{Name: "x", Length: 3}}, Units: "degrees_east", LongName: "longitude"},
		},
		{
			name: "null_units",
			want: Variable{ID: 12, Name: "null_units", DataType: "int", Dimensions: []Dimension{{Name: "x", Length: 3}}, Units: "trimmed"},
		},
		{
			name: "blank_units",
			want: Variable{ID: 13, Name: "blank_units", DataType: "int", Dimensions: []Dimension{{Name: "x", Length: 3}}},
		},
		{
			name: "no_attributes",
			want: Variable{ID: 14, Name: "no_attributes", DataType: "int", Dimensions: []Dimension{{Name: "x", Length: 3}}},
		},
		{
			name: "scalar",
			want: Variable{ID: 15, Name: "scalar", DataType: "int", Dimensions: []Dimension{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dataset.Variable(tt.name)
			if err != nil {
				t.Fatalf("Variable(%q) error = %v", tt.name, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Variable(%q) = %#v, want %#v", tt.name, got, tt.want)
			}
		})
	}

	classic := openNetCDFTestDataset(t, "classic.nc")
	got, err := classic.Variable("temperature")
	want := Variable{
		ID:       3,
		Name:     "temperature",
		DataType: "float",
		Dimensions: []Dimension{
			{Name: "time", Length: 2},
			{Name: "lat", Length: 2},
			{Name: "lon", Length: 3},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("classic Variable(temperature) = (%#v, %v), want (%#v, nil)", got, err, want)
	}
}

func TestDatasetVariableErrors(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "metadata.nc")
	for _, name := range []string{"", " \t\n"} {
		if got, err := dataset.Variable(name); !reflect.DeepEqual(got, Variable{}) || err == nil || err.Error() != "variable name is required" {
			t.Errorf("Variable(%q) = (%#v, %v), want required-name error", name, got, err)
		}
	}
	if got, err := dataset.Variable("missing"); !reflect.DeepEqual(got, Variable{}) {
		t.Errorf("Variable(missing) = %#v, want zero value", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_varid" {
			t.Errorf("Variable(missing) error = %v, want wrapped nc_inq_varid NativeError", err)
		}
	}

	badAttributes := openNetCDFTestDataset(t, "bad_attributes.nc")
	for _, name := range []string{"numeric_units", "numeric_long_name"} {
		if got, err := badAttributes.Variable(name); !reflect.DeepEqual(got, Variable{}) || err == nil || !strings.Contains(err.Error(), "unsupported type") {
			t.Errorf("Variable(%q) = (%#v, %v), want unsupported attribute type error", name, got, err)
		}
	}

	if err := dataset.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got, err := dataset.Variable(""); !reflect.DeepEqual(got, Variable{}) || !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("Variable(blank) after close = (%#v, %v), want ErrDatasetClosed", got, err)
	}
}

func TestDatasetVariables(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "metadata.nc")
	got, err := dataset.Variables()
	if err != nil {
		t.Fatalf("Variables() error = %v", err)
	}
	wantNames := []string{
		"byte_coord", "short_coord", "int_coord", "float_coord", "double_coord",
		"ubyte_coord", "ushort_coord", "uint_coord", "int64_coord", "uint64_coord",
		"text_coord", "empty_coord", "null_units", "blank_units", "no_attributes", "scalar",
	}
	if len(got) != len(wantNames) {
		t.Fatalf("Variables() returned %d variables, want %d", len(got), len(wantNames))
	}
	for id, name := range wantNames {
		if got[id].ID != id || got[id].Name != name {
			t.Errorf("Variables()[%d] = (id=%d, name=%q), want (id=%d, name=%q)", id, got[id].ID, got[id].Name, id, name)
		}
	}
	if got[11].Dimensions == nil || !reflect.DeepEqual(got[11].Dimensions, []Dimension{{Name: "empty", Length: 0}}) {
		t.Errorf("empty_coord dimensions = %#v, want empty dimension of length 0", got[11].Dimensions)
	}

	noVariables := openNetCDFTestDataset(t, "no_variables.nc")
	got, err = noVariables.Variables()
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("Variables() on no-variable dataset = (%#v, %v), want non-nil empty slice", got, err)
	}

	if err := dataset.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got, err := dataset.Variables(); got != nil || !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("Variables() after close = (%v, %v), want ErrDatasetClosed", got, err)
	}
}

func TestDatasetVariablesNativeError(t *testing.T) {
	dataset := &Dataset{id: -1, path: "invalid-id.nc"}
	if got, err := dataset.Variables(); got != nil {
		t.Errorf("Variables() values = %v, want nil", got)
	} else {
		var nativeErr *NativeError
		if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_nvars" || !strings.Contains(err.Error(), "read variable count") {
			t.Errorf("Variables() error = %v, want wrapped nc_inq_nvars NativeError", err)
		}
	}
}

func TestMetadataJSON(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  string
	}{
		{
			name:  "variable with metadata",
			value: Variable{ID: 2, Name: "lat", DataType: "float", Dimensions: []Dimension{{Name: "lat", Length: 2}}, Units: "degrees_north", LongName: "latitude"},
			want:  `{"id":2,"name":"lat","data_type":"float","dimensions":[{"name":"lat","length":2}],"units":"degrees_north","long_name":"latitude"}`,
		},
		{
			name:  "variable with omitted optional attributes",
			value: Variable{ID: 4, Name: "scalar", DataType: "int", Dimensions: []Dimension{}},
			want:  `{"id":4,"name":"scalar","data_type":"int","dimensions":[]}`,
		},
		{
			name:  "zero variable",
			value: Variable{},
			want:  `{"id":0,"name":"","data_type":"","dimensions":null}`,
		},
		{
			name:  "dimension",
			value: Dimension{Name: "time", Length: 0},
			want:  `{"name":"time","length":0}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.value)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("JSON = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestDatasetConcurrentMetadataAndClose(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "metadata.nc")
	const readers = 8
	const iterations = 24
	start := make(chan struct{})
	results := make(chan error, readers*iterations*3+1)
	var wg sync.WaitGroup
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < iterations; j++ {
				if _, err := dataset.Variable("float_coord"); err != nil && !errors.Is(err, ErrDatasetClosed) {
					results <- fmt.Errorf("Variable() error: %w", err)
				}
				if _, err := dataset.Variables(); err != nil && !errors.Is(err, ErrDatasetClosed) {
					results <- fmt.Errorf("Variables() error: %w", err)
				}
				if _, err := dataset.ReadCoordinate("float_coord"); err != nil && !errors.Is(err, ErrDatasetClosed) {
					results <- fmt.Errorf("ReadCoordinate() error: %w", err)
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
}
