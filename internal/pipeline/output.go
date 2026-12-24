package pipeline

import (
	"context"
	"errors"
	"fmt"
	"forecast/internal/archive/pmtiles"
	"forecast/internal/tile"
	"os"
	"path/filepath"
)

type Output struct {
	Progress                                func()
	Format, PMTilesBinary, Output, Variable string
	MinZoom, MaxZoom, TimeIndex             int
}

func GenerateOutput(ctx context.Context, p *tile.Pyramid, b tile.Bounds, o Output) (stats tile.PyramidStats, err error) {
	if o.Format == "directory" {
		w, err := tile.NewFilesystemWriter(o.Output)
		if err != nil {
			return stats, fmt.Errorf("create filesystem writer: %w", err)
		}
		stats, err = p.Generate(ctx, b, w)
		return stats, errors.Join(err, w.Close())
	}
	path := o.Output
	if o.Format == "pmtiles" {
		var dir string
		dir, err = os.MkdirTemp("", "forecast-*")
		if err != nil {
			return stats, err
		}
		defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
		path = filepath.Join(dir, "source.mbtiles")
	}
	w, err := tile.NewMBTilesWriter(ctx, path, tile.MBTilesMetadata{
		Name: o.Variable, Description: fmt.Sprintf("%s time index %d", o.Variable, o.TimeIndex),
		Bounds: b, MinZoom: o.MinZoom, MaxZoom: o.MaxZoom,
	})
	if err != nil {
		return stats, fmt.Errorf("create MBTiles writer: %w", err)
	}
	defer func() { err = errors.Join(err, w.Close()) }()
	var dst tile.Writer = w
	if o.Progress != nil {
		dst = progressTiles{w, o.Progress}
	}
	stats, err = p.Generate(ctx, b, dst)
	if err != nil {
		return stats, err
	}
	if err = w.Commit(); err != nil {
		return stats, fmt.Errorf("commit MBTiles: %w", err)
	}
	if o.Format == "pmtiles" {
		err = pmtiles.Convert(ctx, o.PMTilesBinary, path, o.Output)
	}
	return stats, err
}

type progressTiles struct {
	tile.Writer
	progress func()
}

func (w progressTiles) WriteTile(ctx context.Context, t tile.EncodedTile) error {
	if err := w.Writer.WriteTile(ctx, t); err != nil {
		return err
	}
	w.progress()
	return nil
}
