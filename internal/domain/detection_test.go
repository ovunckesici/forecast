package domain_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"forecast/internal/domain"
)

func TestDetectionResultJSON(t *testing.T) {
	tests := []struct {
		name   string
		result domain.DetectionResult
		want   string
	}{
		{
			name:   "populated",
			result: domain.DetectionResult{Format: domain.FormatGRIB2, Signature: "GRIB2"},
			want:   `{"format":"grib2","signature":"GRIB2"}`,
		},
		{
			name:   "zero values",
			result: domain.DetectionResult{},
			want:   `{"format":"","signature":""}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotJSON, err := json.Marshal(tt.result)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			assertJSONEqual(t, gotJSON, []byte(tt.want))
			var got domain.DetectionResult
			if err := json.Unmarshal([]byte(tt.want), &got); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.result) {
				t.Errorf("decoded result = %#v, want %#v", got, tt.result)
			}
		})
	}
}
