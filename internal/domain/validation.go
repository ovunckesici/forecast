package domain

type ValidationLevel string

const (
	ValidationLevelStructural ValidationLevel = "structural"
	ValidationLevelInventory  ValidationLevel = "inventory"
	ValidationLevelField      ValidationLevel = "field"
)

type ValidationResult struct {
	Format       SourceFormat    `json:"format"`
	Level        ValidationLevel `json:"level"`
	Size         int64           `json:"size"`
	PaddingBytes int64           `json:"padding_bytes"`
}
