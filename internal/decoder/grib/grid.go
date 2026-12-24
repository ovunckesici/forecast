package grib

import "math"

// Grid stores north-to-south latitude rings. Each ring wraps independently.
type Grid struct {
	lat    []float64
	origin float64
	rows   [][]float32
}

func mix(a, b float32, t float64) float32 {
	if t == 0 {
		return a
	}
	if t == 1 {
		return b
	}
	return a + (b-a)*float32(t)
}
func ring(row []float32, u float64) float32 {
	x := u * float64(len(row))
	i := int(x)
	if i == len(row) {
		return row[0]
	}
	return mix(row[i], row[(i+1)%len(row)], x-float64(i))
}
func (g *Grid) Sample(lon, lat float64) (float32, bool) {
	last := len(g.lat) - 1
	if !(lat <= g.lat[0] && lat >= g.lat[last] && lon >= -180 && lon <= 180) {
		return 0, false
	}
	// Gaussian rows are nearly equidistant. Correct the estimate on the actual axis.
	j := min(last-1, int((g.lat[0]-lat)*float64(last)/(g.lat[0]-g.lat[last])))
	for j > 0 && lat > g.lat[j] {
		j--
	}
	for j < last-1 && lat < g.lat[j+1] {
		j++
	}
	u := (lon - g.origin) / 360
	u -= math.Floor(u)
	t := (g.lat[j] - lat) / (g.lat[j] - g.lat[j+1])
	v := mix(ring(g.rows[j], u), ring(g.rows[j+1], u), t)
	return v, v >= 0 && v <= 1
}
