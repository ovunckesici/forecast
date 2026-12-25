package tile

import (
	"errors"
	"fmt"
)

const (
	DefaultTileSize = 256
	MaxZoom         = 30
)

var (
	ErrInvalidZoom      = errors.New("invalid zoom level")
	ErrInvalidZoomRange = errors.New("invalid zoom range")
	ErrInvalidX         = errors.New("invalid x coordinate")
	ErrInvalidY         = errors.New("invalid y coordinate")
)

type XYZ struct {
	X int `json:"x"`
	Y int `json:"y"`
	Z int `json:"z"`
}

func NewXYZ(z, x, y int) (XYZ, error) {
	xyz := XYZ{
		X: x,
		Y: y,
		Z: z,
	}

	if err := xyz.Validate(); err != nil {
		return XYZ{}, err
	}

	return xyz, nil
}

func (t XYZ) Validate() error {
	if t.Z < 0 || t.Z > MaxZoom {
		return fmt.Errorf("%w: %d", ErrInvalidZoom, t.Z)
	}

	n := 1 << t.Z

	if t.X < 0 || t.X >= n {
		return fmt.Errorf("%w: %d", ErrInvalidX, t.X)
	}

	if t.Y < 0 || t.Y >= n {
		return fmt.Errorf("%w: %d", ErrInvalidY, t.Y)
	}

	return nil
}

func (t XYZ) String() string {
	return fmt.Sprintf("%d/%d/%d", t.Z, t.X, t.Y)
}

func (t XYZ) TMSY() (int, error) {
	if err := t.Validate(); err != nil {
		return 0, err
	}

	return (1 << t.Z) - 1 - t.Y, nil
}
