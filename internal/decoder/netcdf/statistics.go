package netcdf

import (
	"errors"
	"math"
)

var ErrNoValidValues = errors.New(
	"frame contains no valid numerical values",
)

type FrameStatistics struct {
	Minimum      float32 `json:"minimum"`
	Maximum      float32 `json:"maximum"`
	Mean         float64 `json:"mean"`
	ValidCount   int     `json:"valid_count"`
	InvalidCount int     `json:"invalid_count"`
}

func (f *Frame) Statistics() (FrameStatistics, error) {
	stats := FrameStatistics{
		Minimum: math.MaxFloat32,
		Maximum: -math.MaxFloat32,
	}

	var sum float64

	for _, value := range f.Values {
		v := float64(value)

		if math.IsNaN(v) || math.IsInf(v, 0) {
			stats.InvalidCount++
			continue
		}

		stats.Minimum = min(stats.Minimum, value)
		stats.Maximum = max(stats.Maximum, value)

		sum += v
		stats.ValidCount++
	}

	if stats.ValidCount == 0 {
		return FrameStatistics{
			InvalidCount: stats.InvalidCount,
		}, ErrNoValidValues
	}

	stats.Mean = sum / float64(stats.ValidCount)

	return stats, nil
}
