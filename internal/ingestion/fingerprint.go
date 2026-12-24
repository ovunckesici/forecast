package ingestion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"forecast/internal/domain"
	"io"
	"io/fs"
)

const fingerprintBufferSize = 1024 * 1024

type Fingerprinter struct {
	fsys fs.FS
}

func NewFingerprinter(fsys fs.FS) (*Fingerprinter, error) {
	if fsys == nil {
		return nil, errors.New("fingerprinter filesystem is required")
	}

	return &Fingerprinter{
		fsys: fsys,
	}, nil
}

func checksumSHA256(
	ctx context.Context,
	reader io.Reader,
	expectedSize int64,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if expectedSize < 0 {
		return "", errors.New("negative source size")
	}

	hasher := sha256.New()

	buffer := make([]byte, fingerprintBufferSize)

	var total int64

	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		n, err := reader.Read(buffer)

		if n > 0 {
			total += int64(n)

			if total > expectedSize {
				return "", fmt.Errorf(
					"%w: expected %d bytes, read at least %d",
					ErrSourceChanged,
					expectedSize,
					total,
				)
			}

			_, _ = hasher.Write(buffer[:n])
		}

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", fmt.Errorf("read fingerprint source: %w", err)
		}

		if n == 0 {
			return "", io.ErrNoProgress
		}
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if total != expectedSize {
		return "", fmt.Errorf(
			"%w: expected %d bytes, read %d",
			ErrSourceChanged,
			expectedSize,
			total,
		)
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func (f *Fingerprinter) Compute(
	ctx context.Context,
	candidate domain.FileCandidate,
) (domain.Fingerprint, error) {
	return f.Copy(ctx, candidate, io.Discard)
}

// Copy writes the exact bytes being hashed and rechecks the source version.
func (f *Fingerprinter) Copy(ctx context.Context, candidate domain.FileCandidate, dst io.Writer) (domain.Fingerprint, error) {
	if err := ctx.Err(); err != nil {
		return domain.Fingerprint{}, err
	}
	file, err := f.fsys.Open(candidate.Path)
	if err != nil {
		return domain.Fingerprint{}, fmt.Errorf(
			"open fingerprint source %q: %w",
			candidate.Path,
			err,
		)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return domain.Fingerprint{}, fmt.Errorf(
			"stat fingerprint source %q: %w",
			candidate.Path,
			err,
		)
	}

	if err := verifyCandidate(candidate, info); err != nil {
		return domain.Fingerprint{}, err
	}

	checksum, err := checksumSHA256(
		ctx,
		io.TeeReader(file, dst),
		candidate.Size,
	)
	if err != nil {
		return domain.Fingerprint{}, fmt.Errorf(
			"compute fingerprint %q: %w",
			candidate.Path,
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return domain.Fingerprint{}, err
	}

	after, err := file.Stat()
	if err != nil {
		return domain.Fingerprint{}, fmt.Errorf(
			"recheck opened source %q: %w",
			candidate.Path,
			err,
		)
	}

	if err := verifyCandidate(candidate, after); err != nil {
		return domain.Fingerprint{}, err
	}

	current, err := fs.Stat(f.fsys, candidate.Path)
	if err != nil {
		return domain.Fingerprint{}, fmt.Errorf(
			"recheck fingerprint source %q: %w",
			candidate.Path,
			err,
		)
	}

	if err := verifyCandidate(candidate, current); err != nil {
		return domain.Fingerprint{}, err
	}

	return domain.Fingerprint{
		Algorithm: domain.FingerprintSHA256,
		Checksum:  checksum,
		Size:      candidate.Size,
	}, nil
}
