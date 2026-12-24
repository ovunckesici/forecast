package domain_test

import (
	"testing"

	"forecast/internal/domain"
)

func TestSourceStatusString(t *testing.T) {
	tests := []struct {
		name   string
		status domain.SourceStatus
		want   string
	}{
		{name: "discovered", status: domain.SourceStatusDiscovered, want: "discovered"},
		{name: "stabilizing", status: domain.SourceStatusStabilizing, want: "stabilizing"},
		{name: "validating", status: domain.SourceStatusValidating, want: "validating"},
		{name: "indexed", status: domain.SourceStatusIndexed, want: "indexed"},
		{name: "processing", status: domain.SourceStatusProcessing, want: "processing"},
		{name: "published", status: domain.SourceStatusPublished, want: "published"},
		{name: "failed", status: domain.SourceStatusFailed, want: "failed"},
		{name: "quarantined", status: domain.SourceStatusQuarantined, want: "quarantined"},
		{name: "superseded", status: domain.SourceStatusSuperseded, want: "superseded"},
		{name: "empty", status: "", want: ""},
		{name: "unknown", status: "unknown-status", want: "unknown-status"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.status.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}
