package domain_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"forecast/internal/domain"
)

func TestSourceFileJSON(t *testing.T) {
	modifiedAt := time.Date(2026, time.February, 3, 4, 5, 6, 0, time.UTC)
	discoveredAt := time.Date(2026, time.February, 3, 4, 6, 7, 0, time.UTC)
	updatedAt := time.Date(2026, time.February, 3, 4, 7, 8, 0, time.UTC)
	indexedAt := time.Date(2026, time.February, 3, 4, 8, 9, 0, time.UTC)
	publishedAt := time.Date(2026, time.February, 3, 4, 9, 10, 0, time.UTC)
	tests := []struct {
		name     string
		source   domain.SourceFile
		wantJSON string
	}{
		{
			name: "populated",
			source: domain.SourceFile{
				ID:     "source-123",
				Path:   "models/run.grib2",
				Name:   "run.grib2",
				Format: domain.FormatGRIB2,
				Size:   9876,
				Fingerprint: domain.Fingerprint{
					Algorithm: domain.FingerprintSHA256,
					Checksum:  "abc123",
					Size:      9876,
				},
				Status:       domain.SourceStatusIndexed,
				ModifiedAt:   modifiedAt,
				DiscoveredAt: discoveredAt,
				UpdatedAt:    updatedAt,
				IndexedAt:    &indexedAt,
				PublishedAt:  &publishedAt,
			},
			wantJSON: `{"id":"source-123","path":"models/run.grib2","name":"run.grib2","format":"grib2","size":9876,"status":"indexed","modified_at":"2026-02-03T04:05:06Z","discovered_at":"2026-02-03T04:06:07Z","updated_at":"2026-02-03T04:07:08Z","indexed_at":"2026-02-03T04:08:09Z","published_at":"2026-02-03T04:09:10Z","fingerprint":{"algorithm":"sha256","checksum":"abc123","size":9876}}`,
		},
		{
			name:     "zero values and nullable dates",
			source:   domain.SourceFile{},
			wantJSON: `{"id":"","path":"","name":"","format":"","size":0,"status":"","modified_at":"0001-01-01T00:00:00Z","discovered_at":"0001-01-01T00:00:00Z","updated_at":"0001-01-01T00:00:00Z","indexed_at":null,"published_at":null,"fingerprint":{"algorithm":"","checksum":"","size":0}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := json.Marshal(tt.source)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			assertJSONEqual(t, encoded, []byte(tt.wantJSON))

			var decoded domain.SourceFile
			if err := json.Unmarshal([]byte(tt.wantJSON), &decoded); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(decoded, tt.source) {
				t.Errorf("decoded source = %#v, want %#v", decoded, tt.source)
			}
		})
	}
}
