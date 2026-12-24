package domain_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"forecast/internal/domain"
)

func TestFileCandidateJSON(t *testing.T) {
	modifiedAt := time.Date(2026, time.January, 2, 3, 4, 5, 6, time.UTC)
	tests := []struct {
		name      string
		candidate domain.FileCandidate
		wantJSON  string
	}{
		{
			name: "populated",
			candidate: domain.FileCandidate{
				Path:       "models/run.grib2",
				Name:       "run.grib2",
				Extension:  ".grib2",
				Size:       1234,
				ModifiedAt: modifiedAt,
			},
			wantJSON: `{"path":"models/run.grib2","name":"run.grib2","extension":".grib2","size":1234,"modified_at":"2026-01-02T03:04:05.000000006Z"}`,
		},
		{
			name:      "zero values",
			candidate: domain.FileCandidate{},
			wantJSON:  `{"path":"","name":"","extension":"","size":0,"modified_at":"0001-01-01T00:00:00Z"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := json.Marshal(tt.candidate)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			assertJSONEqual(t, encoded, []byte(tt.wantJSON))

			var decoded domain.FileCandidate
			if err := json.Unmarshal([]byte(tt.wantJSON), &decoded); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(decoded, tt.candidate) {
				t.Errorf("decoded candidate = %#v, want %#v", decoded, tt.candidate)
			}
		})
	}
}

func assertJSONEqual(t *testing.T, got, want []byte) {
	t.Helper()

	var gotValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("could not decode actual JSON %s: %v", got, err)
	}
	var wantValue any
	if err := json.Unmarshal(want, &wantValue); err != nil {
		t.Fatalf("could not decode expected JSON %s: %v", want, err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("JSON = %s, want %s", got, want)
	}
}
