package ingestion

import (
	"context"
	"fmt"
	"forecast/internal/domain"
	"io/fs"
)

// Inspect selects the decoder from the verified signature. Extensions filter scans only.
func Inspect(ctx context.Context, fsys fs.FS, c domain.FileCandidate) (domain.SourceFormat, error) {
	d, err := NewDetector(fsys)
	if err != nil {
		return domain.FormatUnknown, err
	}
	v, err := NewValidator(fsys)
	if err != nil {
		return domain.FormatUnknown, err
	}
	result, err := d.Detect(ctx, c)
	if err != nil {
		return domain.FormatUnknown, fmt.Errorf("detect file %q: %w", c.Path, err)
	}
	if _, err = v.Validate(ctx, c, result); err != nil {
		return domain.FormatUnknown, fmt.Errorf("validate file %q: %w", c.Path, err)
	}
	return result.Format, nil
}
