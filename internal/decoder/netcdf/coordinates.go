package netcdf

import (
	"errors"
	"fmt"
	"strings"
)

func (d *Dataset) ReadCoordinate(name string) ([]float64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.closed {
		return nil, ErrDatasetClosed
	}

	if strings.TrimSpace(name) == "" {
		return nil, errors.New("coordinate name is required")
	}

	variable, err := nativeVariableByName(d.id, name)
	if err != nil {
		return nil, fmt.Errorf(
			"read coordinate metadata %q: %w",
			name,
			err,
		)
	}

	if len(variable.Dimensions) != 1 {
		return nil, fmt.Errorf(
			"coordinate %q must have exactly one dimension, got %d",
			name,
			len(variable.Dimensions),
		)
	}

	length := variable.Dimensions[0].Length

	values, err := nativeReadCoordinate(
		d.id,
		variable.ID,
		length,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"read coordinate %q: %w",
			name,
			err,
		)
	}

	return values, nil
}
