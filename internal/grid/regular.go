package grid

import (
	"errors"
	"fmt"
	"math"
)

var (
	ErrInvalidGrid = errors.New("invalid regular grid")

	ErrIrregularAxis = errors.New(
		"coordinate axis is not regular",
	)
)

type RegularGrid struct {
	width  int
	height int

	originX float64
	originY float64

	stepX float64
	stepY float64

	values []float32
}

func axisStep(values []float64) (float64, error) {
	if len(values) < 2 {
		return 0, ErrInvalidGrid
	}

	step := (values[len(values)-1] - values[0]) /
		float64(len(values)-1)

	if step == 0 ||
		math.IsNaN(step) ||
		math.IsInf(step, 0) {

		return 0, ErrIrregularAxis
	}

	tolerance := max(
		1e-9,
		math.Abs(step)*1e-5,
	)

	for i, value := range values {
		expected := values[0] + float64(i)*step

		if math.IsNaN(value) ||
			math.IsInf(value, 0) ||
			math.Abs(expected-value) > tolerance {

			return 0, fmt.Errorf(
				"%w: index=%d expected=%f got=%f",
				ErrIrregularAxis,
				i,
				expected,
				value,
			)
		}
	}

	return step, nil
}

func NewRegularGrid(
	longitudes []float64,
	latitudes []float64,
	values []float32,
) (*RegularGrid, error) {
	width := len(longitudes)
	height := len(latitudes)

	if width < 2 || height < 2 {
		return nil, ErrInvalidGrid
	}

	if height > math.MaxInt/width {
		return nil, fmt.Errorf(
			"%w: dimension overflow",
			ErrInvalidGrid,
		)
	}

	if len(values) != width*height {
		return nil, fmt.Errorf(
			"%w: got %d values, expected %d",
			ErrInvalidGrid,
			len(values),
			width*height,
		)
	}

	stepX, err := axisStep(longitudes)
	if err != nil {
		return nil, fmt.Errorf("longitude: %w", err)
	}

	stepY, err := axisStep(latitudes)
	if err != nil {
		return nil, fmt.Errorf("latitude: %w", err)
	}

	return &RegularGrid{
		width:   width,
		height:  height,
		originX: longitudes[0],
		originY: latitudes[0],
		stepX:   stepX,
		stepY:   stepY,
		values:  values,
	}, nil
}

func (g *RegularGrid) GridPosition(
	longitude float64,
	latitude float64,
) (float64, float64, bool) {
	x := (longitude - g.originX) / g.stepX
	y := (latitude - g.originY) / g.stepY

	const epsilon = 1e-9

	maxX := float64(g.width - 1)
	maxY := float64(g.height - 1)

	if math.IsNaN(x) ||
		math.IsNaN(y) ||
		x < -epsilon ||
		y < -epsilon ||
		x > maxX+epsilon ||
		y > maxY+epsilon {

		return 0, 0, false
	}

	x = max(0, min(maxX, x))
	y = max(0, min(maxY, y))

	return x, y, true
}

func (g *RegularGrid) GeographicBounds() (west, south, east, north float64) {
	lastX := g.originX + float64(g.width-1)*g.stepX
	lastY := g.originY + float64(g.height-1)*g.stepY

	west = min(g.originX, lastX)
	east = max(g.originX, lastX)

	south = min(g.originY, lastY)
	north = max(g.originY, lastY)

	return west, south, east, north
}
