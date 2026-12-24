package pipeline

import (
	"context"
	"fmt"
	"time"

	"forecast/internal/decoder/grib"
	"forecast/internal/decoder/netcdf"
	"forecast/internal/domain"
	"forecast/internal/grid"
	"forecast/internal/tile"
)

type emitFrame func(int, time.Time, time.Time, tile.Sampler, tile.Bounds) error

func walkFrames(ctx context.Context, path string, format domain.SourceFormat, emit emitFrame) error {
	if format.IsGRIB() {
		seen := make(map[int64]bool)
		world := tile.Bounds{West: -180, East: 180, South: -tile.MaxMercatorLatitude, North: tile.MaxMercatorLatitude}
		return grib.Walk(ctx, path, func(frame grib.Frame) error {
			if seen[frame.Valid.Unix()] {
				return fmt.Errorf("ambiguous GRIB: duplicate valid time %s", frame.Valid)
			}
			seen[frame.Valid.Unix()] = true
			return emit(len(seen)-1, frame.Run, frame.Valid, frame.Grid, world)
		})
	}
	ds, err := netcdf.Open(path)
	if err != nil {
		return err
	}
	defer ds.Close()
	run, times, err := ds.ForecastTimes()
	if err != nil {
		return err
	}
	var lon, lat []float64
	for i, valid := range times {
		if err := ctx.Err(); err != nil {
			return err
		}
		frame, err := ds.ReadFrame("tcc", i)
		if err != nil {
			return err
		}
		if i == 0 {
			if frame.Variable.Units != "0-1" {
				return fmt.Errorf("unsupported cloud units %q", frame.Variable.Units)
			}
			lon, lat, err = coordinates(ds, frame)
			if err != nil {
				return err
			}
		}
		g, err := grid.NewRegularGrid(lon, lat, frame.Values)
		if err != nil {
			return err
		}
		w, s, e, n := g.GeographicBounds()
		if err := emit(i, run, valid, g, tile.Bounds{West: w, South: s, East: e, North: n}); err != nil {
			return err
		}
	}
	return nil
}
