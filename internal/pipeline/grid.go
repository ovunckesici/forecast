package pipeline

import (
	"errors"
	"fmt"
	"forecast/internal/decoder/netcdf"
	"forecast/internal/grid"
)

func coordinates(
	dataset *netcdf.Dataset,
	frame *netcdf.Frame,
) ([]float64, []float64, error) {
	dimensions := frame.Variable.Dimensions

	if len(dimensions) != 3 {
		return nil, nil, netcdf.ErrInvalidFrameDimensions
	}

	latitudes, err := dataset.ReadCoordinate(
		dimensions[1].Name,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("read latitudes: %w", err)
	}

	longitudes, err := dataset.ReadCoordinate(
		dimensions[2].Name,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("read longitudes: %w", err)
	}

	if len(longitudes) != frame.Width ||
		len(latitudes) != frame.Height {

		return nil, nil, errors.New(
			"coordinate dimensions do not match frame",
		)
	}

	return longitudes, latitudes, nil
}
func LoadRegularGrid(ds *netcdf.Dataset, frame *netcdf.Frame) (*grid.RegularGrid, error) {
	lon, lat, err := coordinates(ds, frame)
	if err != nil {
		return nil, err
	}
	return grid.NewRegularGrid(lon, lat, frame.Values)
}
