package tile

import (
	"context"
	"errors"
	"fmt"
	"forecast/internal/rendering"
	"image"
	"math"
)

type Sampler interface {
	Sample(
		longitude float64,
		latitude float64,
	) (float32, bool)
}

type Generator struct {
	sampler Sampler
	palette rendering.Palette
	size    int
}

type Result struct {
	XYZ         XYZ
	Image       *image.NRGBA
	ValidPixels int
}

func (r Result) Empty() bool {
	return r.ValidPixels == 0
}

func NewGenerator(
	sampler Sampler,
	palette rendering.Palette,
	size int,
) (*Generator, error) {
	if sampler == nil {
		return nil, errors.New("sampler is required")
	}

	if palette == nil {
		return nil, errors.New("palette is required")
	}

	if size != 256 && size != 512 {
		return nil, fmt.Errorf(
			"unsupported tile size %d",
			size,
		)
	}

	return &Generator{
		sampler: sampler,
		palette: palette,
		size:    size,
	}, nil
}

func pixelCoordinates(
	xyz XYZ,
	size int,
) ([]float64, []float64) {
	longitudes := make([]float64, size)
	latitudes := make([]float64, size)

	n := math.Exp2(float64(xyz.Z))

	for i := range size {
		offset := (float64(i) + 0.5) / float64(size)

		if size == DataSize {
			offset = float64(i) / float64(size-1)
		}
		worldX := (float64(xyz.X) + offset) / n
		worldY := (float64(xyz.Y) + offset) / n

		longitudes[i] = WorldXToLongitude(worldX)
		latitudes[i] = WorldYToLatitude(worldY)
	}

	return longitudes, latitudes
}

func (g *Generator) Generate(
	ctx context.Context,
	xyz XYZ,
) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	if err := xyz.Validate(); err != nil {
		return Result{}, err
	}

	longitudes, latitudes := pixelCoordinates(xyz, g.size)

	img := image.NewNRGBA(
		image.Rect(0, 0, g.size, g.size),
	)

	validPixels := 0

	for y, latitude := range latitudes {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}

		for x, longitude := range longitudes {
			value, valid := g.sampler.Sample(
				longitude,
				latitude,
			)

			if !valid {
				continue
			}

			pixel := g.palette(value)

			img.SetNRGBA(x, y, pixel)

			validPixels++
		}
	}

	return Result{
		XYZ:         xyz,
		Image:       img,
		ValidPixels: validPixels,
	}, nil
}

const DataSize = 257

func NewDataGenerator(s Sampler) (*Generator, error) {
	if s == nil {
		return nil, errors.New("sampler is required")
	}
	return &Generator{sampler: s, palette: rendering.CloudData, size: DataSize}, nil
}
