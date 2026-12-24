package ingestion

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"forecast/internal/domain"
	"io"
	"io/fs"
)

const (
	grib1MinimumSize  int64 = 12
	grib2MinimumSize  int64 = 20
	netCDFMinimumSize int64 = 8
	gribTailWindow    int64 = 4096
)

var (
	ErrIncompleteSource   = errors.New("incomplete source file")
	ErrInvalidGRIBTrailer = errors.New(
		"invalid GRIB end marker",
	)
	ErrUnsupportedValidationFormat = errors.New(
		"unsupported validation format",
	)
	ErrRandomAccessRequired = errors.New(
		"source does not support random access",
	)
)

var gribEndMarker = []byte("7777")

type Validator struct {
	fsys fs.FS
}

func NewValidator(fsys fs.FS) (*Validator, error) {
	if fsys == nil {
		return nil, errors.New("nil filesystem")
	}
	return &Validator{
		fsys: fsys,
	}, nil
}

func validateMinimumSize(
	size int64,
	format domain.SourceFormat,
) error {
	var minimum int64

	switch format {
	case domain.FormatGRIB1:
		minimum = grib1MinimumSize

	case domain.FormatGRIB2:
		minimum = grib2MinimumSize

	case domain.FormatNetCDF3, domain.FormatNetCDF4:
		minimum = netCDFMinimumSize

	default:
		return fmt.Errorf(
			"%w: %s",
			ErrUnsupportedValidationFormat,
			format,
		)
	}

	if size < minimum {
		return fmt.Errorf(
			"%w: size=%d minimum=%d",
			ErrIncompleteSource,
			size,
			minimum,
		)
	}

	return nil
}

func validateGRIBTrailer(
	reader io.ReaderAt,
	size int64,
) (int64, error) {
	if size < int64(len(gribEndMarker)) {
		return 0, ErrIncompleteSource
	}

	window := min(size, gribTailWindow)

	buffer := make([]byte, window)

	offset := size - window

	n, err := reader.ReadAt(buffer, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, fmt.Errorf("read GRIB trailer: %w", err)
	}

	if int64(n) != window {
		return 0, ErrIncompleteSource
	}

	trimmed := bytes.TrimRight(buffer, "\x00")

	padding := int64(len(buffer) - len(trimmed))

	if !bytes.HasSuffix(trimmed, gribEndMarker) {
		return 0, ErrInvalidGRIBTrailer
	}

	return padding, nil
}

func (v *Validator) Validate(
	ctx context.Context,
	candidate domain.FileCandidate,
	detection *domain.DetectionResult,
) (domain.ValidationResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ValidationResult{}, err
	}

	if detection == nil {
		return domain.ValidationResult{},
			errors.New("detection result is required")
	}

	if err := validateMinimumSize(
		candidate.Size,
		detection.Format,
	); err != nil {
		return domain.ValidationResult{}, err
	}

	file, err := v.fsys.Open(candidate.Path)
	if err != nil {
		return domain.ValidationResult{}, fmt.Errorf(
			"open source %q: %w",
			candidate.Path,
			err,
		)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return domain.ValidationResult{}, fmt.Errorf(
			"stat source %q: %w",
			candidate.Path,
			err,
		)
	}

	if err := verifyCandidate(candidate, info); err != nil {
		return domain.ValidationResult{}, err
	}

	result := domain.ValidationResult{
		Format: detection.Format,
		Level:  domain.ValidationLevelStructural,
		Size:   candidate.Size,
	}

	if detection.Format.IsGRIB() {
		reader, ok := file.(io.ReaderAt)
		if !ok {
			return domain.ValidationResult{},
				ErrRandomAccessRequired
		}

		padding, err := validateGRIBTrailer(
			reader,
			candidate.Size,
		)
		if err != nil {
			return domain.ValidationResult{}, fmt.Errorf(
				"validate GRIB source %q: %w",
				candidate.Path,
				err,
			)
		}

		result.PaddingBytes = padding
	}

	if err := ctx.Err(); err != nil {
		return domain.ValidationResult{}, err
	}

	current, err := fs.Stat(v.fsys, candidate.Path)
	if err != nil {
		return domain.ValidationResult{}, fmt.Errorf(
			"recheck source %q: %w",
			candidate.Path,
			err,
		)
	}

	if err := verifyCandidate(candidate, current); err != nil {
		return domain.ValidationResult{}, err
	}

	return result, nil
}
