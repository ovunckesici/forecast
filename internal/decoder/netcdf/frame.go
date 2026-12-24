package netcdf

import (
	"errors"
	"fmt"
	"strings"
)

type Frame struct {
	Variable  Variable  `json:"variable"`
	TimeIndex int       `json:"time_index"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Values    []float32 `json:"-"`
}

func (f *Frame) At(x, y int) (float32, error) {
	if x < 0 || x >= f.Width || y < 0 || y >= f.Height {
		return 0, fmt.Errorf(
			"grid coordinate out of bounds: x=%d y=%d width=%d height=%d",
			x,
			y,
			f.Width,
			f.Height,
		)
	}

	index := y*f.Width + x

	if index < 0 || index >= len(f.Values) {
		return 0, fmt.Errorf(
			"invalid frame buffer: index=%d length=%d",
			index,
			len(f.Values),
		)
	}

	return f.Values[index], nil
}

func (f *Frame) Len() int {
	return len(f.Values)
}

func (f *Frame) SizeBytes() int64 {
	return int64(len(f.Values)) * 4
}

func (d *Dataset) ReadFrame(
	name string,
	timeIndex int,
) (*Frame, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.closed {
		return nil, ErrDatasetClosed
	}

	if strings.TrimSpace(name) == "" {
		return nil, errors.New("variable name is required")
	}

	variable, err := nativeVariableByName(d.id, name)
	if err != nil {
		return nil, fmt.Errorf(
			"read frame metadata %q: %w",
			name,
			err,
		)
	}

	if err := validateFrameVariable(variable, timeIndex); err != nil {
		return nil, err
	}

	height := variable.Dimensions[1].Length
	width := variable.Dimensions[2].Length

	values, err := nativeReadFrame(
		d.id,
		variable.ID,
		timeIndex,
		width,
		height,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"read frame %q at time index %d: %w",
			name,
			timeIndex,
			err,
		)
	}

	return &Frame{
		Variable:  variable,
		TimeIndex: timeIndex,
		Width:     width,
		Height:    height,
		Values:    values,
	}, nil
}
