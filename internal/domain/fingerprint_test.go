package domain_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"forecast/internal/domain"
)

func TestFingerprintSHA256Value(t *testing.T) {
	if got, want := string(domain.FingerprintSHA256), "sha256"; got != want {
		t.Errorf("FingerprintSHA256 = %q, want %q", got, want)
	}
}

func TestFingerprintString(t *testing.T) {
	tests := []struct {
		name        string
		fingerprint domain.Fingerprint
		want        string
	}{
		{
			name: "sha256",
			fingerprint: domain.Fingerprint{
				Algorithm: domain.FingerprintSHA256,
				Checksum:  "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
				Size:      3,
			},
			want: "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		},
		{name: "zero value", want: ":"},
		{
			name:        "unknown algorithm remains visible",
			fingerprint: domain.Fingerprint{Algorithm: "future", Checksum: "sum", Size: 1},
			want:        "future:sum",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.fingerprint.String(); got != tt.want {
				t.Errorf("Fingerprint.String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFingerprintJSON(t *testing.T) {
	tests := []struct {
		name        string
		fingerprint domain.Fingerprint
		want        string
	}{
		{
			name: "populated",
			fingerprint: domain.Fingerprint{
				Algorithm: domain.FingerprintSHA256,
				Checksum:  "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
				Size:      3,
			},
			want: `{"algorithm":"sha256","checksum":"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad","size":3}`,
		},
		{name: "zero values", fingerprint: domain.Fingerprint{}, want: `{"algorithm":"","checksum":"","size":0}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := json.Marshal(tt.fingerprint)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			assertJSONEqual(t, encoded, []byte(tt.want))

			var decoded domain.Fingerprint
			if err := json.Unmarshal([]byte(tt.want), &decoded); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(decoded, tt.fingerprint) {
				t.Errorf("decoded fingerprint = %#v, want %#v", decoded, tt.fingerprint)
			}
		})
	}
}
