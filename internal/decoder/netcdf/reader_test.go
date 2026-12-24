package netcdf

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateFrameVariable(t *testing.T) {
	validVariable := func(dataType string, latitudeName string, longitudeName string) Variable {
		return Variable{
			Name:     "temperature",
			DataType: dataType,
			Dimensions: []Dimension{
				{Name: "time", Length: 3},
				{Name: latitudeName, Length: 2},
				{Name: longitudeName, Length: 4},
			},
		}
	}

	tests := []struct {
		name      string
		variable  Variable
		timeIndex int
		wantErr   error
		wantText  string
	}{
		{name: "float with full coordinate names first index", variable: validVariable("float", "latitude", "longitude"), timeIndex: 0},
		{name: "double with abbreviated coordinate names last index", variable: validVariable("double", "lat", "lon"), timeIndex: 2},
		{name: "float with abbreviated latitude", variable: validVariable("float", "lat", "longitude"), timeIndex: 1},
		{name: "double with abbreviated longitude", variable: validVariable("double", "latitude", "lon"), timeIndex: 1},
		{
			name:      "too few dimensions",
			variable:  Variable{Name: "temperature", DataType: "float", Dimensions: []Dimension{{Name: "time", Length: 3}, {Name: "latitude", Length: 2}}},
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  `variable "temperature" has 2 dimensions`,
		},
		{
			name: "too many dimensions",
			variable: Variable{Name: "temperature", DataType: "float", Dimensions: []Dimension{
				{Name: "time", Length: 3}, {Name: "latitude", Length: 2}, {Name: "longitude", Length: 4}, {Name: "level", Length: 5},
			}},
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  `variable "temperature" has 4 dimensions`,
		},
		{
			name:      "time dimension out of order",
			variable:  Variable{DataType: "float", Dimensions: []Dimension{{Name: "latitude", Length: 2}, {Name: "time", Length: 3}, {Name: "longitude", Length: 4}}},
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  `expected time dimension, got "latitude"`,
		},
		{
			name:      "spatial dimensions out of order",
			variable:  Variable{DataType: "float", Dimensions: []Dimension{{Name: "time", Length: 3}, {Name: "longitude", Length: 4}, {Name: "latitude", Length: 2}}},
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  `expected latitude dimension, got "longitude"`,
		},
		{
			name:      "unsupported latitude dimension name",
			variable:  Variable{DataType: "float", Dimensions: []Dimension{{Name: "time", Length: 3}, {Name: "y", Length: 2}, {Name: "longitude", Length: 4}}},
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  `expected latitude dimension, got "y"`,
		},
		{
			name:      "unsupported longitude dimension name",
			variable:  Variable{DataType: "float", Dimensions: []Dimension{{Name: "time", Length: 3}, {Name: "latitude", Length: 2}, {Name: "x", Length: 4}}},
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  `expected longitude dimension, got "x"`,
		},
		{
			name: "zero latitude length",
			variable: func() Variable {
				variable := validVariable("float", "latitude", "longitude")
				variable.Dimensions[1].Length = 0
				return variable
			}(),
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  "invalid grid size 4x0",
		},
		{
			name: "negative latitude length",
			variable: func() Variable {
				variable := validVariable("float", "latitude", "longitude")
				variable.Dimensions[1].Length = -2
				return variable
			}(),
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  "invalid grid size 4x-2",
		},
		{
			name: "zero longitude length",
			variable: func() Variable {
				variable := validVariable("float", "latitude", "longitude")
				variable.Dimensions[2].Length = 0
				return variable
			}(),
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  "invalid grid size 0x2",
		},
		{
			name: "negative longitude length",
			variable: func() Variable {
				variable := validVariable("float", "latitude", "longitude")
				variable.Dimensions[2].Length = -4
				return variable
			}(),
			timeIndex: 0,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  "invalid grid size -4x2",
		},
		{
			name: "empty time dimension",
			variable: func() Variable {
				variable := validVariable("float", "latitude", "longitude")
				variable.Dimensions[0].Length = 0
				return variable
			}(),
			timeIndex: 0,
			wantErr:   ErrTimeIndexOutOfRange,
			wantText:  "index=0 available=0",
		},
		{
			name:      "negative time index",
			variable:  validVariable("double", "latitude", "longitude"),
			timeIndex: -1,
			wantErr:   ErrTimeIndexOutOfRange,
			wantText:  "index=-1 available=3",
		},
		{
			name:      "time index at dimension length",
			variable:  validVariable("double", "latitude", "longitude"),
			timeIndex: 3,
			wantErr:   ErrTimeIndexOutOfRange,
			wantText:  "index=3 available=3",
		},
		{
			name: "negative time dimension length",
			variable: func() Variable {
				variable := validVariable("float", "latitude", "longitude")
				variable.Dimensions[0].Length = -1
				return variable
			}(),
			timeIndex: 0,
			wantErr:   ErrTimeIndexOutOfRange,
			wantText:  "index=0 available=-1",
		},
		{
			name:      "unsupported data type",
			variable:  validVariable("int", "latitude", "longitude"),
			timeIndex: 0,
			wantErr:   ErrUnsupportedFrameType,
			wantText:  `"int"`,
		},
		{
			name:      "dimension validation precedes index and type",
			variable:  Variable{DataType: "int", Dimensions: []Dimension{{Name: "time", Length: 3}, {Name: "y", Length: 0}, {Name: "longitude", Length: 4}}},
			timeIndex: -1,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  `expected latitude dimension, got "y"`,
		},
		{
			name: "grid validation precedes index and type",
			variable: func() Variable {
				variable := validVariable("int", "latitude", "longitude")
				variable.Dimensions[2].Length = 0
				return variable
			}(),
			timeIndex: -1,
			wantErr:   ErrInvalidFrameDimensions,
			wantText:  "invalid grid size 0x2",
		},
		{
			name:      "index validation precedes unsupported type",
			variable:  validVariable("int", "latitude", "longitude"),
			timeIndex: 3,
			wantErr:   ErrTimeIndexOutOfRange,
			wantText:  "index=3 available=3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFrameVariable(tt.variable, tt.timeIndex)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("validateFrameVariable() error = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("validateFrameVariable() error = %v, want errors.Is(_, %v)", err, tt.wantErr)
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("validateFrameVariable() error = %v, want text %q", err, tt.wantText)
			}
		})
	}
}

func BenchmarkRegionalTCCFrame(b *testing.B) {
	path := filepath.Join(
		"..",
		"..",
		"..",
		"testdata",
		"GKT_20260701_00UTC_Regional_TCC.nc",
	)

	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		b.Skip("regional TCC dataset is unavailable")
	}

	dataset, err := Open(path)
	if err != nil {
		b.Fatal(err)
	}
	defer dataset.Close()

	b.ReportAllocs()
	b.SetBytes(918 * 452 * 4)

	for b.Loop() {
		frame, err := dataset.ReadFrame("tcc", 0)
		if err != nil {
			b.Fatal(err)
		}

		if frame.Len() != 414936 {
			b.Fatal("unexpected frame length")
		}
	}
}
