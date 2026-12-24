package netcdf

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestFrameAt(t *testing.T) {
	frame := &Frame{Width: 3, Height: 2, Values: []float32{1, 2, 3, 4, 5, 6}}
	tests := []struct {
		name    string
		x       int
		y       int
		want    float32
		wantErr string
	}{
		{name: "first cell", x: 0, y: 0, want: 1},
		{name: "row-major second row", x: 1, y: 1, want: 5},
		{name: "last cell", x: 2, y: 1, want: 6},
		{name: "negative x", x: -1, y: 0, wantErr: "out of bounds"},
		{name: "negative y", x: 0, y: -1, wantErr: "out of bounds"},
		{name: "x at width", x: 3, y: 0, wantErr: "out of bounds"},
		{name: "y at height", x: 0, y: 2, wantErr: "out of bounds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := frame.At(tt.x, tt.y)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("At(%d, %d) error = %v, want %q", tt.x, tt.y, err, tt.wantErr)
				}
				if got != 0 {
					t.Errorf("At(%d, %d) value = %v, want zero on error", tt.x, tt.y, got)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("At(%d, %d) = (%v, %v), want (%v, nil)", tt.x, tt.y, got, err, tt.want)
			}
		})
	}

	shortBuffer := &Frame{Width: 2, Height: 2, Values: []float32{1, 2, 3}}
	if got, err := shortBuffer.At(1, 1); got != 0 || err == nil || !strings.Contains(err.Error(), "invalid frame buffer") {
		t.Errorf("At() with short buffer = (%v, %v), want invalid frame buffer error", got, err)
	}
}

func TestFrameLenAndSizeBytes(t *testing.T) {
	tests := []struct {
		name      string
		values    []float32
		wantLen   int
		wantBytes int64
	}{
		{name: "nil buffer", wantLen: 0, wantBytes: 0},
		{name: "empty buffer", values: []float32{}, wantLen: 0, wantBytes: 0},
		{name: "populated buffer", values: []float32{1, 2, 3}, wantLen: 3, wantBytes: 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frame := &Frame{Values: tt.values}
			if got := frame.Len(); got != tt.wantLen {
				t.Errorf("Len() = %d, want %d", got, tt.wantLen)
			}
			if got := frame.SizeBytes(); got != tt.wantBytes {
				t.Errorf("SizeBytes() = %d, want %d", got, tt.wantBytes)
			}
		})
	}
}

func TestFrameJSON(t *testing.T) {
	frame := Frame{
		Variable: Variable{
			ID:         3,
			Name:       "temperature",
			DataType:   "double",
			Dimensions: []Dimension{{Name: "time", Length: 2}, {Name: "latitude", Length: 2}, {Name: "longitude", Length: 3}},
			Units:      "K",
			LongName:   "air temperature",
		},
		TimeIndex: 1,
		Width:     3,
		Height:    2,
		Values:    []float32{7, 8, 9, 10, 11, 12},
	}
	got, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	want := `{"variable":{"id":3,"name":"temperature","data_type":"double","dimensions":[{"name":"time","length":2},{"name":"latitude","length":2},{"name":"longitude","length":3}],"units":"K","long_name":"air temperature"},"time_index":1,"width":3,"height":2}`
	if string(got) != want {
		t.Errorf("JSON = %s, want %s", got, want)
	}
}

func TestDatasetReadFrame(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "frames.nc")
	tests := []struct {
		name      string
		timeIndex int
		want      []float32
	}{
		{name: "first double frame", timeIndex: 0, want: []float32{1, 2, 3, 4, 5, 6}},
		{name: "second double frame", timeIndex: 1, want: []float32{7, 8, 9, 10, 11, 12}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dataset.ReadFrame("temperature", tt.timeIndex)
			if err != nil {
				t.Fatalf("ReadFrame() error = %v", err)
			}
			wantVariable := Variable{
				ID:         0,
				Name:       "temperature",
				DataType:   "double",
				Dimensions: []Dimension{{Name: "time", Length: 2}, {Name: "latitude", Length: 2}, {Name: "longitude", Length: 3}},
				Units:      "K",
				LongName:   "air temperature",
			}
			if got.Variable.ID != wantVariable.ID || got.Variable.Name != wantVariable.Name || got.Variable.DataType != wantVariable.DataType || !reflect.DeepEqual(got.Variable.Dimensions, wantVariable.Dimensions) || got.Variable.Units != wantVariable.Units || got.Variable.LongName != wantVariable.LongName {
				t.Errorf("ReadFrame().Variable = %#v, want %#v", got.Variable, wantVariable)
			}
			if got.TimeIndex != tt.timeIndex || got.Width != 3 || got.Height != 2 {
				t.Errorf("ReadFrame() metadata = (time=%d, width=%d, height=%d), want (time=%d, width=3, height=2)", got.TimeIndex, got.Width, got.Height, tt.timeIndex)
			}
			if !reflect.DeepEqual(got.Values, tt.want) {
				t.Errorf("ReadFrame().Values = %v, want %v", got.Values, tt.want)
			}
		})
	}

	classic := openNetCDFTestDataset(t, "classic.nc")
	got, err := classic.ReadFrame("temperature", 1)
	if err != nil || !reflect.DeepEqual(got.Values, []float32{7, 8, 9, 10, 11, 12}) || got.Width != 3 || got.Height != 2 {
		t.Errorf("classic ReadFrame() = (%#v, %v), want second 2x3 frame", got, err)
	}
}

func TestDatasetReadFrameValidationErrors(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "frames.nc")
	tests := []struct {
		name         string
		variableName string
		timeIndex    int
		wantErr      error
		wantText     string
	}{
		{name: "blank variable name", variableName: " \t", timeIndex: 0, wantText: "variable name is required"},
		{name: "scalar variable", variableName: "scalar", timeIndex: 0, wantErr: ErrInvalidFrameDimensions},
		{name: "coordinate rank", variableName: "latitude", timeIndex: 0, wantErr: ErrInvalidFrameDimensions},
		{name: "bad spatial dimension name", variableName: "wrong_dimensions", timeIndex: 0, wantErr: ErrInvalidFrameDimensions},
		{name: "zero length grid dimension", variableName: "zero_grid", timeIndex: 0, wantErr: ErrInvalidFrameDimensions},
		{name: "unsupported data type", variableName: "integer_grid", timeIndex: 0, wantErr: ErrUnsupportedFrameType},
		{name: "negative time index", variableName: "temperature", timeIndex: -1, wantErr: ErrTimeIndexOutOfRange},
		{name: "time index at end", variableName: "temperature", timeIndex: 2, wantErr: ErrTimeIndexOutOfRange},
		{name: "unknown variable", variableName: "missing", timeIndex: 0, wantText: "read frame metadata"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frame, err := dataset.ReadFrame(tt.variableName, tt.timeIndex)
			if frame != nil {
				t.Errorf("ReadFrame(%q) returned frame %#v on error", tt.variableName, frame)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("ReadFrame(%q) error = %v, want %v", tt.variableName, err, tt.wantErr)
			}
			if tt.wantText != "" && (err == nil || !strings.Contains(err.Error(), tt.wantText)) {
				t.Errorf("ReadFrame(%q) error = %v, want text %q", tt.variableName, err, tt.wantText)
			}
			if tt.name == "unknown variable" {
				var nativeErr *NativeError
				if !errors.As(err, &nativeErr) || nativeErr.Operation != "nc_inq_varid" {
					t.Errorf("ReadFrame(missing) error = %v, want wrapped nc_inq_varid NativeError", err)
				}
			}
		})
	}

	if got, err := dataset.ReadFrame("precision", 0); err != nil {
		t.Fatalf("ReadFrame(precision) error = %v", err)
	} else {
		want := []float32{1, 1.000000238418579, math.MaxFloat32, -1, -1.000000238418579, -math.MaxFloat32}
		if !reflect.DeepEqual(got.Values, want) {
			t.Errorf("ReadFrame(precision).Values = %v, want %v", got.Values, want)
		}
	}

	if err := dataset.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got, err := dataset.ReadFrame("", 0); got != nil || !errors.Is(err, ErrDatasetClosed) {
		t.Errorf("ReadFrame() after Close = (%#v, %v), want ErrDatasetClosed", got, err)
	}
}

func TestDatasetReadFrameConcurrentWithClose(t *testing.T) {
	dataset := openNetCDFTestDataset(t, "frames.nc")
	const readers = 8
	const iterations = 24
	start := make(chan struct{})
	results := make(chan error, readers*iterations+1)
	var wg sync.WaitGroup
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < iterations; j++ {
				frame, err := dataset.ReadFrame("temperature", j%2)
				if err == nil && (frame.Width != 3 || frame.Height != 2 || len(frame.Values) != 6) {
					results <- errors.New("ReadFrame() returned unexpected frame shape")
				}
				if err != nil && !errors.Is(err, ErrDatasetClosed) {
					results <- err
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
