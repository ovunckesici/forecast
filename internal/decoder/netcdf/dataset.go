package netcdf

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var ErrDatasetClosed = errors.New("netcdf dataset is closed")

type Dataset struct {
	mu     sync.RWMutex
	id     int
	path   string
	closed bool
}

func Open(path string) (*Dataset, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("netcdf dataset path is required")
	}

	id, err := nativeOpen(path)
	if err != nil {
		return nil, fmt.Errorf(
			"open dataset %q: %w",
			path,
			err,
		)
	}

	return &Dataset{
		id:   id,
		path: path,
	}, nil
}

func (d *Dataset) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.closed {
		return nil
	}

	if err := nativeClose(d.id); err != nil {
		return fmt.Errorf(
			"close dataset %q: %w",
			d.path,
			err,
		)
	}

	d.closed = true

	return nil
}

func (d *Dataset) Path() string {
	return d.path
}

func (d *Dataset) DimensionCount() (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.closed {
		return 0, ErrDatasetClosed
	}

	count, err := nativeDimensionCount(d.id)
	if err != nil {
		return 0, fmt.Errorf(
			"read dimension count: %w",
			err,
		)
	}

	return count, nil
}

func (d *Dataset) DimensionLength(name string) (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.closed {
		return 0, ErrDatasetClosed
	}

	if strings.TrimSpace(name) == "" {
		return 0, errors.New("dimension name is required")
	}

	length, err := nativeDimensionLength(d.id, name)
	if err != nil {
		return 0, fmt.Errorf(
			"read dimension %q: %w",
			name,
			err,
		)
	}

	return length, nil
}
