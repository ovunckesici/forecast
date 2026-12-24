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

const headerSize = 8

var (
	ErrUnknownFormat            = errors.New("unknown format")
	ErrUnsupportedGRIBEdition   = errors.New("unsupported GRIB edition")
	ErrUnsupportedNetCDFVersion = errors.New("unsupported NetCDF version")
	ErrIncompleteHeader         = errors.New("incomplete header")
	ErrSourceChanged            = errors.New("source changed")
)

var (
	gribMagic   = []byte{0x47, 0x52, 0x49, 0x42}
	netCDFMagic = []byte{0x43, 0x44, 0x46}
	hdf5Magic   = []byte{
		0x89, 0x48, 0x44, 0x46,
		0x0D, 0x0A, 0x1A, 0x0A,
	}
)

type Detector struct {
	fsys fs.FS
}

func NewDetector(fsys fs.FS) (*Detector, error) {
	if fsys == nil {
		return nil, errors.New("fsys cannot be nil")
	}

	return &Detector{fsys: fsys}, nil
}

func detectHeader(header []byte) (*domain.DetectionResult, error) {
	if len(header) < headerSize {
		return &domain.DetectionResult{}, ErrIncompleteHeader
	}

	switch {
	case bytes.HasPrefix(header, gribMagic):
		return detectGRIB(header[7])
	case bytes.HasPrefix(header, netCDFMagic):
		return detectNetCDF(header[3])
	case bytes.HasPrefix(header, hdf5Magic):
		return &domain.DetectionResult{Format: domain.FormatNetCDF4, Signature: "HDF5"}, nil

	default:
		return &domain.DetectionResult{}, ErrUnknownFormat
	}
}

func detectGRIB(edition byte) (*domain.DetectionResult, error) {
	switch edition {
	case 1:
		return &domain.DetectionResult{Format: domain.FormatGRIB1, Signature: "GRIB1"}, nil
	case 2:
		return &domain.DetectionResult{Format: domain.FormatGRIB2, Signature: "GRIB2"}, nil
	default:
		return &domain.DetectionResult{}, fmt.Errorf("%w: %d", ErrUnsupportedGRIBEdition, edition)
	}
}

func detectNetCDF(version byte) (*domain.DetectionResult, error) {
	switch version {
	case 1, 2, 5:
		return &domain.DetectionResult{Format: domain.FormatNetCDF3, Signature: fmt.Sprintf("CDF-%d", version)}, nil
	default:
		return &domain.DetectionResult{}, fmt.Errorf("%w: %d", ErrUnsupportedNetCDFVersion, version)
	}
}

func verifyCandidate(candidate domain.FileCandidate, info fs.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s", ErrSourceChanged, candidate.Path)
	}

	if candidate.Size != info.Size() || !candidate.ModifiedAt.Equal(info.ModTime()) {
		return fmt.Errorf("%w: %s", ErrSourceChanged, candidate.Path)
	}

	return nil
}

func (d *Detector) Detect(ctx context.Context, candidate domain.FileCandidate) (*domain.DetectionResult, error) {
	if err := ctx.Err(); err != nil {
		return &domain.DetectionResult{}, err
	}

	file, err := d.fsys.Open(candidate.Path)

	if err != nil {
		return &domain.DetectionResult{}, fmt.Errorf("%w: %s", err, candidate.Path)
	}

	defer file.Close()

	info, err := file.Stat()

	if err != nil {
		return &domain.DetectionResult{}, fmt.Errorf("%w: %s", err, candidate.Path)
	}

	if err := verifyCandidate(candidate, info); err != nil {
		return &domain.DetectionResult{}, err
	}

	var header [headerSize]byte
	if _, err := io.ReadFull(file, header[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return &domain.DetectionResult{}, fmt.Errorf("%w: %s", ErrIncompleteHeader, candidate.Path)
		}
		return &domain.DetectionResult{}, fmt.Errorf("%w: %s", err, candidate.Path)
	}

	if err := ctx.Err(); err != nil {
		return &domain.DetectionResult{}, err
	}

	current, err := fs.Stat(d.fsys, candidate.Path)

	if err != nil {
		return &domain.DetectionResult{}, fmt.Errorf("%w: %s", err, candidate.Path)
	}

	if err := verifyCandidate(candidate, current); err != nil {
		return &domain.DetectionResult{}, err
	}

	result, err := detectHeader(header[:])

	if err != nil {
		return &domain.DetectionResult{}, fmt.Errorf("%w: %s", err, candidate.Path)
	}

	return result, nil
}
