package grid

import "math"

func finite(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

func (g *RegularGrid) Sample(
	longitude float64,
	latitude float64,
) (float32, bool) {
	x, y, ok := g.GridPosition(longitude, latitude)
	if !ok {
		return 0, false
	}

	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))

	x1 := min(x0+1, g.width-1)
	y1 := min(y0+1, g.height-1)

	dx := x - float64(x0)
	dy := y - float64(y0)

	q00 := g.values[y0*g.width+x0]
	q10 := g.values[y0*g.width+x1]
	q01 := g.values[y1*g.width+x0]
	q11 := g.values[y1*g.width+x1]

	samples := [4]float32{
		q00,
		q10,
		q01,
		q11,
	}

	weights := [4]float64{
		(1 - dx) * (1 - dy),
		dx * (1 - dy),
		(1 - dx) * dy,
		dx * dy,
	}

	var result float64

	for i, value := range samples {
		if weights[i] == 0 {
			continue
		}

		if !finite(value) {
			return 0, false
		}

		result += float64(value) * weights[i]
	}

	return float32(result), true
}
