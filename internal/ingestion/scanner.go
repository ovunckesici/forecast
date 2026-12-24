package ingestion

import (
	"context"
	"errors"
	"fmt"
	"forecast/internal/config"
	"forecast/internal/domain"
	"io/fs"
	"path"
	"strings"
)

type Scanner struct {
	fsys       fs.FS
	recursive  bool
	extensions map[string]struct{}
}

func NewScanner(fsys fs.FS, cfg config.IngestionConfig) (*Scanner, error) {
	if fsys == nil {
		return nil, errors.New("scanner filesystem is required")
	}

	if cfg.FollowSymlinks {
		return nil, errors.New("follow symlinks not yet supported")
	}

	if len(cfg.Extensions) == 0 {
		return nil, errors.New("scanner extensions are required")
	}

	extensions := make(map[string]struct{}, len(cfg.Extensions))

	for _, e := range cfg.Extensions {
		extensions[strings.ToLower(e)] = struct{}{}
	}

	return &Scanner{
		fsys:       fsys,
		recursive:  cfg.Recursive,
		extensions: extensions,
	}, nil
}

func (s *Scanner) Scan(ctx context.Context) ([]domain.FileCandidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	candidates := make([]domain.FileCandidate, 0)

	err := fs.WalkDir(s.fsys, ".", func(filePath string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}

		if walkErr != nil {
			return fmt.Errorf("walk dir: %q %w", filePath, walkErr)
		}

		if entry.IsDir() {
			if filePath != "." && !s.recursive {
				return fs.SkipDir
			}

			return nil
		}

		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}

		ext := strings.ToLower(path.Ext(entry.Name()))

		if _, ok := s.extensions[ext]; !ok {
			return nil
		}

		info, err := entry.Info()

		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}

			return fmt.Errorf("read file info %q: %w", filePath, err)
		}

		if !info.Mode().IsRegular() {
			return nil
		}

		candidates = append(candidates, domain.FileCandidate{
			Path:       filePath,
			Name:       entry.Name(),
			Extension:  ext,
			Size:       info.Size(),
			ModifiedAt: info.ModTime().UTC(),
		})

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("scan filesystem: %w", err)
	}

	return candidates, nil
}
