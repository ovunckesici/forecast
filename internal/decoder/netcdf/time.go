package netcdf

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// ForecastTimes uses the GKT convention that the CF epoch is the model run.
func (d *Dataset) ForecastTimes() (time.Time, []time.Time, error) {
	v, err := d.Variable("time")
	if err != nil {
		return time.Time{}, nil, err
	}
	offsets, err := d.ReadCoordinate("time")
	if err != nil {
		return time.Time{}, nil, err
	}
	return decodeTimes(v.Units, offsets)
}

func decodeTimes(units string, offsets []float64) (time.Time, []time.Time, error) {
	unit, origin, _ := strings.Cut(units, " since ")
	scale := map[string]float64{"hours": 3600, "minutes": 60, "seconds": 1, "days": 86400}[unit]
	origin = strings.Replace(strings.TrimSpace(origin), " ", "T", 1)
	run, err := time.Parse(time.RFC3339, origin)
	if err != nil {
		run, err = time.Parse("2006-01-02T15:04:05", origin)
	}
	if err != nil || scale == 0 || len(offsets) == 0 || run.Nanosecond() != 0 {
		return time.Time{}, nil, fmt.Errorf("unsupported forecast time axis %q", units)
	}
	run = run.UTC()
	frames := make([]time.Time, len(offsets))
	for i, x := range offsets {
		s := x * scale
		if math.IsNaN(s) || s < 0 || s > float64(math.MaxInt64/int64(time.Second)) || math.Abs(s-math.Round(s)) > 1e-6 {
			return time.Time{}, nil, fmt.Errorf("invalid time offset %v", x)
		}
		frames[i] = run.Add(time.Duration(math.Round(s)) * time.Second)
		if i > 0 && !frames[i].After(frames[i-1]) {
			return time.Time{}, nil, fmt.Errorf("non-increasing time at %d", i)
		}
	}
	return run, frames, nil
}
