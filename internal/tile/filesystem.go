package tile

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type FilesystemWriter struct {
	root *os.Root
}

func NewFilesystemWriter(
	directory string,
) (*FilesystemWriter, error) {
	if strings.TrimSpace(directory) == "" {
		return nil, errors.New("output directory is required")
	}

	if err := os.MkdirAll(directory, 0o755); err != nil {
		return nil, fmt.Errorf(
			"create tile directory: %w",
			err,
		)
	}

	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, fmt.Errorf(
			"open tile directory: %w",
			err,
		)
	}

	return &FilesystemWriter{
		root: root,
	}, nil
}

func (w *FilesystemWriter) WriteTile(
	ctx context.Context,
	tile EncodedTile,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := tile.XYZ.Validate(); err != nil {
		return err
	}

	if len(tile.Data) == 0 {
		return errors.New("empty encoded tile")
	}

	directory := filepath.Join(
		strconv.Itoa(tile.XYZ.Z),
		strconv.Itoa(tile.XYZ.X),
	)

	if err := w.root.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("create tile directory: %w", err)
	}

	filename := filepath.Join(
		directory,
		strconv.Itoa(tile.XYZ.Y)+".webp",
	)

	file, err := w.root.OpenFile(
		filename,
		os.O_CREATE|os.O_WRONLY|os.O_EXCL,
		0o644,
	)
	if err != nil {
		return fmt.Errorf("create tile %s: %w", filename, err)
	}

	_, writeErr := file.Write(tile.Data)

	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(
			err,
			w.root.Remove(filename),
		)
	}

	return nil
}

func (w *FilesystemWriter) Close() error {
	return w.root.Close()
}
