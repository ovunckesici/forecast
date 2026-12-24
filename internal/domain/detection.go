package domain

type DetectionResult struct {
	Format    SourceFormat `json:"format"`
	Signature string       `json:"signature"`
}
