package netcdf

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestFrameStatistics(t *testing.T) {
	tests := []struct {
		name    string
		values  []float32
		want    FrameStatistics
		wantErr error
	}{
		{
			name: "mixed valid and invalid values",
			values: []float32{
				math.MaxFloat32,
				float32(math.NaN()),
				-4,
				float32(math.Inf(1)),
				10,
				float32(math.Inf(-1)),
			},
			want: FrameStatistics{
				Minimum:      -4,
				Maximum:      math.MaxFloat32,
				Mean:         (float64(math.MaxFloat32) - 4 + 10) / 3,
				ValidCount:   3,
				InvalidCount: 3,
			},
		},
		{
			name:    "empty frame",
			values:  []float32{},
			want:    FrameStatistics{},
			wantErr: ErrNoValidValues,
		},
		{
			name: "only invalid values",
			values: []float32{
				float32(math.NaN()),
				float32(math.Inf(1)),
				float32(math.Inf(-1)),
			},
			want:    FrameStatistics{InvalidCount: 3},
			wantErr: ErrNoValidValues,
		},
		{
			name:   "single finite value",
			values: []float32{7.25},
			want: FrameStatistics{
				Minimum:    7.25,
				Maximum:    7.25,
				Mean:       7.25,
				ValidCount: 1,
			},
		},
		{
			name:   "float32 values accumulated at float64 precision",
			values: []float32{16_777_216, 1, -16_777_216},
			want: FrameStatistics{
				Minimum:    -16_777_216,
				Maximum:    16_777_216,
				Mean:       1.0 / 3,
				ValidCount: 3,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&Frame{Values: tt.values}).Statistics()
			if !errors.Is(err, tt.wantErr) {
				if err != nil || tt.wantErr != nil {
					t.Fatalf("Statistics() error = %v, want %v", err, tt.wantErr)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Statistics() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestFrameStatisticsJSON(t *testing.T) {
	got, err := json.Marshal(FrameStatistics{
		Minimum:      -1.5,
		Maximum:      8,
		Mean:         2.25,
		ValidCount:   4,
		InvalidCount: 2,
	})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	want := `{"minimum":-1.5,"maximum":8,"mean":2.25,"valid_count":4,"invalid_count":2}`
	if string(got) != want {
		t.Errorf("JSON = %s, want %s", got, want)
	}
}
