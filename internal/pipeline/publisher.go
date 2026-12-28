// Package pipeline publishes verified cloud frames in source order.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"forecast/internal/archive/pmtiles"
	"forecast/internal/catalog"
	"forecast/internal/domain"
	"forecast/internal/ingestion"
	"forecast/internal/rendering"
	"forecast/internal/tile"
)

type Options struct {
	DataTiles                      bool
	Binary                         string
	Workers, MaxZoom, Priority     int
	ExplicitZoom, ExplicitPriority bool
}
type Publisher struct {
	catalog  *catalog.Catalog
	opts     Options
	out      io.Writer
	progress func()
}

func NewPublisher(dir string, opts Options, out io.Writer, progress func()) (*Publisher, error) {
	if opts.Workers < 1 || opts.Workers > 256 {
		return nil, fmt.Errorf("invalid worker count: %d", opts.Workers)
	}
	if opts.MaxZoom < 0 || opts.MaxZoom > tile.MaxZoom {
		return nil, tile.ErrInvalidZoom
	}
	binary, err := exec.LookPath(opts.Binary)
	if err != nil {
		return nil, fmt.Errorf("locate PMTiles converter: %w", err)
	}
	opts.Binary = binary
	c, err := catalog.Open(dir)
	if err != nil {
		return nil, err
	}
	if progress == nil {
		progress = func() {}
	}
	return &Publisher{c, opts, out, progress}, nil
}
func (p *Publisher) Close() error                    { return p.catalog.Close() }
func (p *Publisher) Ready(ctx context.Context) error { return p.catalog.Ready(ctx) }

type job struct {
	data    bool
	index   int
	archive catalog.Archive
	input   string // empty for an existing PMTiles archive
}

func (p *Publisher) Publish(ctx context.Context, src *ingestion.Fingerprinter, candidate domain.FileCandidate, format domain.SourceFormat) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !format.IsSupported() {
		return ingestion.ErrUnknownFormat
	}
	dir, err := os.MkdirTemp("", "forecast-publish-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	snap, err := os.Create(filepath.Join(dir, "source"))
	if err != nil {
		return err
	}
	fp, copyErr := src.Copy(ctx, candidate, progressWriter{snap, p.progress})
	if err = errors.Join(copyErr, snap.Close()); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	p.progress()
	opts := p.opts
	if format.IsGRIB() {
		if !opts.ExplicitZoom {
			opts.MaxZoom = 4
		}
		if !opts.ExplicitPriority {
			opts.Priority = 50
		}
	}
	// An unbuffered handoff bounds disk usage to one conversion and one render.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	jobs := make(chan job)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for j := range jobs {
			if err := p.commit(ctx, j); err != nil {
				cancel(fmt.Errorf("publish frame %d: %w", j.index, err))
				return
			}
			p.progress()
		}
	}()
	emit := func(i int, run, valid time.Time, grid tile.Sampler, b tile.Bounds) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := fmt.Sprintf("cloud-v1-%s-z%d-%d.pmtiles", fp.Checksum, opts.MaxZoom, valid.Unix())
		enqueue := func(data bool) error {
			j := job{data: data, index: i, archive: catalog.Archive{File: name, Run: run, Valid: valid, Priority: opts.Priority, MaxZoom: opts.MaxZoom, Bounds: b}}
			if data {
				j.archive.File = j.archive.DataFile()
			}
			if _, err := os.Lstat(filepath.Join(p.catalog.Dir, j.archive.File)); os.IsNotExist(err) {
				j.input = filepath.Join(dir, fmt.Sprintf("%d-%t.mbtiles", i, data))
				if err := render(ctx, opts, grid, j, p.progress); err != nil {
					return fmt.Errorf("render frame %d: %w", i, err)
				}
			} else if err != nil {
				return err
			}
			select {
			case jobs <- j:
				return nil
			case <-ctx.Done():
				return context.Cause(ctx)
			}
		}
		if opts.DataTiles {
			if err := enqueue(true); err != nil {
				return err
			}
		}
		return enqueue(false)
	}
	err = walkFrames(ctx, snap.Name(), format, emit)
	close(jobs)
	<-done
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return err
}

func render(ctx context.Context, opts Options, grid tile.Sampler, j job, progress func()) error {
	var gen *tile.Generator
	var err error
	variable := "tcc"
	if j.data {
		gen, err = tile.NewDataGenerator(grid)
		variable = "tcc-grid257-v1"
	} else {
		gen, err = tile.NewGenerator(grid, rendering.CloudOverlay, 256)
	}
	if err != nil {
		return err
	}
	pyramid, err := tile.NewPyramid(gen, tile.PyramidOptions{Workers: opts.Workers, MaxZoom: opts.MaxZoom})
	if err != nil {
		return err
	}
	_, err = GenerateOutput(ctx, pyramid, j.archive.Bounds, Output{Progress: progress, Format: "mbtiles", Variable: variable, TimeIndex: j.index, MaxZoom: opts.MaxZoom, Output: j.input})
	return err
}
func (p *Publisher) commit(ctx context.Context, j job) error {
	path := filepath.Join(p.catalog.Dir, j.archive.File)
	if j.input == "" {
		if err := exec.CommandContext(ctx, p.opts.Binary, "verify", path).Run(); err != nil {
			return fmt.Errorf("verify %s: %w", path, err)
		}
	} else {
		if err := pmtiles.Convert(ctx, p.opts.Binary, j.input, path); err != nil {
			return err
		}
		if err := os.Remove(j.input); err != nil {
			return err
		}
	}
	if j.data {
		return nil
	}
	if err := p.catalog.Put(ctx, j.archive); err != nil {
		return err
	}
	_, err := fmt.Fprintf(p.out, "%d %s %s\n", j.index+1, j.archive.Valid, j.archive.File)
	return err
}

type progressWriter struct {
	io.Writer
	progress func()
}

func (w progressWriter) Write(data []byte) (int, error) {
	n, err := w.Writer.Write(data)
	if n > 0 {
		w.progress()
	}
	return n, err
}
