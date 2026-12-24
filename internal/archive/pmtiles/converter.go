package pmtiles

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func Convert(ctx context.Context, binary, input, output string) (err error) {
	if err = ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(input) == "" || strings.TrimSpace(output) == "" {
		return errors.New("input and output paths are required")
	}
	input, err = filepath.Abs(input)
	if err != nil {
		return err
	}
	output, err = filepath.Abs(output)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(output); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(output), ".pmtiles-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	staged := filepath.Join(dir, "tiles.pmtiles")
	for _, args := range [][]string{{"convert", input, staged}, {"verify", staged}} {
		data, runErr := exec.CommandContext(ctx, binary, args...).CombinedOutput()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if runErr != nil {
			return fmt.Errorf("%s %s: %w: %s", binary, args[0], runErr, strings.TrimSpace(string(data)))
		}
	}
	return os.Link(staged, output)
}
