package domain_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"forecast/internal/domain"
)

func TestValidationLevelValues(t *testing.T) {
	tests := []struct {
		name  string
		level domain.ValidationLevel
		want  string
	}{
		{name: "structural", level: domain.ValidationLevelStructural, want: "structural"},
		{name: "inventory", level: domain.ValidationLevelInventory, want: "inventory"},
		{name: "field", level: domain.ValidationLevelField, want: "field"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.level); got != tt.want {
				t.Errorf("ValidationLevel = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidationResultJSON(t *testing.T) {
	tests := []struct {
		name   string
		result domain.ValidationResult
		want   string
	}{
		{
			name: "populated",
			result: domain.ValidationResult{
				Format:       domain.FormatGRIB2,
				Level:        domain.ValidationLevelStructural,
				Size:         12345,
				PaddingBytes: 7,
			},
			want: `{"format":"grib2","level":"structural","size":12345,"padding_bytes":7}`,
		},
		{
			name:   "zero values",
			result: domain.ValidationResult{},
			want:   `{"format":"","level":"","size":0,"padding_bytes":0}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := json.Marshal(tt.result)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			assertJSONEqual(t, encoded, []byte(tt.want))

			var decoded domain.ValidationResult
			if err := json.Unmarshal([]byte(tt.want), &decoded); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(decoded, tt.result) {
				t.Errorf("decoded validation result = %#v, want %#v", decoded, tt.result)
			}
		})
	}
}
