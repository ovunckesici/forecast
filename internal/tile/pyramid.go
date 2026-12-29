package tile

import (
	"context"
	"errors"
	"fmt"
	"forecast/internal/rendering/webp"
	"sync"
	"time"
)

type PyramidOptions struct {
	MinZoom int
	MaxZoom int
	Workers int
}

type PyramidStats struct {
	Candidates int64         `json:"candidates"`
	Written    int64         `json:"written"`
	Skipped    int64         `json:"skipped"`
	Bytes      int64         `json:"bytes"`
	Duration   time.Duration `json:"duration_ns"`
}

type Pyramid struct {
	generator *Generator
	options   PyramidOptions
}

type pyramidResult struct {
	tile    EncodedTile
	skipped bool
}

func NewPyramid(
	generator *Generator,
	options PyramidOptions,
) (*Pyramid, error) {
	if generator == nil {
		return nil, errors.New("tile generator is required")
	}

	if options.Workers <= 0 || options.Workers > 256 {
		return nil, fmt.Errorf(
			"invalid worker count: %d",
			options.Workers,
		)
	}

	if options.MinZoom < 0 ||
		options.MaxZoom > MaxZoom ||
		options.MinZoom > options.MaxZoom {

		return nil, ErrInvalidZoomRange
	}

	return &Pyramid{
		generator: generator,
		options:   options,
	}, nil
}

func produceTileJobs(
	ctx context.Context,
	ranges []TileRange,
	jobs chan<- XYZ,
) {
	defer close(jobs)

	for _, coverage := range ranges {
		for x := coverage.MinX; x <= coverage.MaxX; x++ {
			for y := coverage.MinY; y <= coverage.MaxY; y++ {
				xyz := XYZ{
					Z: coverage.Zoom,
					X: x,
					Y: y,
				}

				select {
				case <-ctx.Done():
					return

				case jobs <- xyz:
				}
			}
		}
	}
}

func (p *Pyramid) processTile(
	ctx context.Context,
	xyz XYZ,
) (pyramidResult, error) {
	result, err := p.generator.Generate(ctx, xyz)
	if err != nil {
		return pyramidResult{}, fmt.Errorf(
			"generate tile %s: %w",
			xyz,
			err,
		)
	}

	if result.Empty() {
		return pyramidResult{
			skipped: true,
		}, nil
	}

	if err := ctx.Err(); err != nil {
		return pyramidResult{}, err
	}

	encoder := webp.EncodeLossless
	if result.Image.Rect.Dx() == DataSize {
		encoder = webp.EncodeGrid
	}
	data, err := encoder(result.Image)
	if err != nil {
		return pyramidResult{}, fmt.Errorf(
			"encode tile %s: %w",
			xyz,
			err,
		)
	}

	return pyramidResult{
		tile: EncodedTile{
			XYZ:  xyz,
			Data: data,
		},
	}, nil
}

func (p *Pyramid) worker(
	ctx context.Context,
	jobs <-chan XYZ,
	results chan<- pyramidResult,
) error {
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)

		case xyz, ok := <-jobs:
			if !ok {
				return nil
			}

			result, err := p.processTile(ctx, xyz)
			if err != nil {
				return err
			}

			select {
			case <-ctx.Done():
				return context.Cause(ctx)

			case results <- result:
			}
		}
	}
}

func (p *Pyramid) Generate(
	parent context.Context,
	bounds Bounds,
	writer Writer,
) (PyramidStats, error) {
	startedAt := time.Now()

	if writer == nil {
		return PyramidStats{}, errors.New("tile writer is required")
	}

	if err := parent.Err(); err != nil {
		return PyramidStats{}, err
	}

	ranges, err := CalculatePyramidCoverage(
		bounds,
		p.options.MinZoom,
		p.options.MaxZoom,
	)
	if err != nil {
		return PyramidStats{}, err
	}

	stats := PyramidStats{
		Candidates: CountTiles(ranges),
	}

	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)

	bufferSize := p.options.Workers * 2

	jobs := make(chan XYZ, bufferSize)
	results := make(chan pyramidResult, bufferSize)

	var workers sync.WaitGroup
	var producer sync.WaitGroup

	producer.Go(func() {
		produceTileJobs(ctx, ranges, jobs)
	})

	for range p.options.Workers {
		workers.Go(func() {
			if err := p.worker(ctx, jobs, results); err != nil {
				cancel(err)
			}
		})
	}

	go func() {
		workers.Wait()
		close(results)
	}()

	for result := range results {
		if ctx.Err() != nil {
			continue
		}

		if result.skipped {
			stats.Skipped++
			continue
		}

		if err := writer.WriteTile(ctx, result.tile); err != nil {
			cancel(fmt.Errorf(
				"write tile %s: %w",
				result.tile.XYZ,
				err,
			))

			continue
		}

		stats.Written++
		stats.Bytes += int64(len(result.tile.Data))
	}

	producer.Wait()

	stats.Duration = time.Since(startedAt)

	if err := context.Cause(ctx); err != nil {
		return stats, err
	}

	if stats.Written+stats.Skipped != stats.Candidates {
		return stats, fmt.Errorf(
			"incomplete pyramid: candidates=%d written=%d skipped=%d",
			stats.Candidates,
			stats.Written,
			stats.Skipped,
		)
	}

	return stats, nil
}
