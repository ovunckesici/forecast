package domain

type SourceStatus string

const (
	SourceStatusDiscovered  SourceStatus = "discovered"
	SourceStatusStabilizing SourceStatus = "stabilizing"
	SourceStatusValidating  SourceStatus = "validating"
	SourceStatusIndexed     SourceStatus = "indexed"
	SourceStatusProcessing  SourceStatus = "processing"
	SourceStatusPublished   SourceStatus = "published"
	SourceStatusFailed      SourceStatus = "failed"
	SourceStatusQuarantined SourceStatus = "quarantined"
	SourceStatusSuperseded  SourceStatus = "superseded"
)

func (s SourceStatus) String() string {
	return string(s)
}
