package netcdf

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidFrameDimensions = errors.New(
		"invalid frame dimensions",
	)

	ErrTimeIndexOutOfRange = errors.New(
		"time index out of range",
	)

	ErrUnsupportedFrameType = errors.New(
		"unsupported frame data type",
	)
)

func validateFrameVariable(
	variable Variable,
	timeIndex int,
) error {
	if len(variable.Dimensions) != 3 {
		return fmt.Errorf(
			"%w: variable %q has %d dimensions",
			ErrInvalidFrameDimensions,
			variable.Name,
			len(variable.Dimensions),
		)
	}

	timeDim := variable.Dimensions[0]
	latDim := variable.Dimensions[1]
	lonDim := variable.Dimensions[2]

	if timeDim.Name != "time" {
		return fmt.Errorf(
			"%w: expected time dimension, got %q",
			ErrInvalidFrameDimensions,
			timeDim.Name,
		)
	}

	if latDim.Name != "latitude" && latDim.Name != "lat" {
		return fmt.Errorf(
			"%w: expected latitude dimension, got %q",
			ErrInvalidFrameDimensions,
			latDim.Name,
		)
	}

	if lonDim.Name != "longitude" && lonDim.Name != "lon" {
		return fmt.Errorf(
			"%w: expected longitude dimension, got %q",
			ErrInvalidFrameDimensions,
			lonDim.Name,
		)
	}

	if latDim.Length <= 0 || lonDim.Length <= 0 {
		return fmt.Errorf(
			"%w: invalid grid size %dx%d",
			ErrInvalidFrameDimensions,
			lonDim.Length,
			latDim.Length,
		)
	}

	if timeIndex < 0 || timeIndex >= timeDim.Length {
		return fmt.Errorf(
			"%w: index=%d available=%d",
			ErrTimeIndexOutOfRange,
			timeIndex,
			timeDim.Length,
		)
	}

	switch variable.DataType {
	case "float", "double":
		return nil

	default:
		return fmt.Errorf(
			"%w: %q",
			ErrUnsupportedFrameType,
			variable.DataType,
		)
	}
}
