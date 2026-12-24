package netcdf

import (
	"errors"
	"fmt"
	"strings"
)

type Dimension struct {
	Name   string `json:"name"`
	Length int    `json:"length"`
}

type Variable struct {
	ID         int         `json:"id"`
	Name       string      `json:"name"`
	DataType   string      `json:"data_type"`
	Dimensions []Dimension `json:"dimensions"`
	Units      string      `json:"units,omitempty"`
	LongName   string      `json:"long_name,omitempty"`
}

func (d *Dataset) Variable(name string) (Variable, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.closed {
		return Variable{}, ErrDatasetClosed
	}

	if strings.TrimSpace(name) == "" {
		return Variable{}, errors.New("variable name is required")
	}

	return nativeVariableByName(d.id, name)
}

func (d *Dataset) Variables() ([]Variable, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.closed {
		return nil, ErrDatasetClosed
	}

	count, err := nativeVariableCount(d.id)
	if err != nil {
		return nil, fmt.Errorf("read variable count: %w", err)
	}

	variables := make([]Variable, 0, count)

	for id := 0; id < count; id++ {
		variable, err := nativeVariableByID(d.id, id)
		if err != nil {
			return nil, fmt.Errorf(
				"read variable %d: %w",
				id,
				err,
			)
		}

		variables = append(variables, variable)
	}

	return variables, nil
}
