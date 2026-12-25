package tile

import (
	"errors"
	"fmt"
	"math"
)

const (
	MaxMercatorLatitude = 85.05112877980659
	degToRad            = math.Pi / 180
	radToDeg            = 180 / math.Pi
)

var (
	ErrInvalidBounds     = errors.New("invalid bounds")
	ErrInvalidCoordinate = errors.New("invalid coordinate")
)

type Bounds struct {
	West  float64 `json:"west"`
	East  float64 `json:"east"`
	South float64 `json:"south"`
	North float64 `json:"north"`
}

func LongitudeToWorldX(lon float64) float64 {
	return (lon + 180) / 360
}

func WorldXToLongitude(x float64) float64 {
	return x*360 - 180
}

func LatitudeToWorldY(lat float64) float64 {
	lat = max(-MaxMercatorLatitude, min(MaxMercatorLatitude, lat))

	radians := lat * degToRad

	y := (1 - math.Asinh(math.Tan(radians))/math.Pi) / 2

	return max(0, min(1, y))
}

func WorldYToLatitude(y float64) float64 {
	return math.Atan(math.Sinh(math.Pi*(1-2*y))) * radToDeg
}

func FromLonLat(longitude float64, latitude float64, zoom int) (XYZ, error) {
	if zoom < 0 || zoom > MaxZoom {
		return XYZ{}, ErrInvalidZoom
	}

	if math.IsNaN(longitude) ||
		math.IsNaN(latitude) ||
		longitude < -180 ||
		longitude > 180 ||
		latitude < -90 ||
		latitude > 90 {

		return XYZ{}, ErrInvalidCoordinate
	}

	n := 1 << zoom

	worldX := LongitudeToWorldX(longitude)
	worldY := LatitudeToWorldY(latitude)

	x := int(math.Floor(worldX * float64(n)))
	y := int(math.Floor(worldY * float64(n)))

	x = max(0, min(n-1, x))
	y = max(0, min(n-1, y))

	return NewXYZ(zoom, x, y)
}

func (t XYZ) Bounds() (Bounds, error) {
	if err := t.Validate(); err != nil {
		return Bounds{}, err
	}

	n := math.Exp2(float64(t.Z))

	return Bounds{
		West:  WorldXToLongitude(float64(t.X) / n),
		East:  WorldXToLongitude(float64(t.X+1) / n),
		South: WorldYToLatitude(float64(t.Y+1) / n),
		North: WorldYToLatitude(float64(t.Y) / n),
	}, nil
}

func (t XYZ) PixelLonLat(px int, py int, size int) (float64, float64, error) {
	if err := t.Validate(); err != nil {
		return 0, 0, err
	}

	if size <= 0 || px < 0 || py < 0 || px >= size || py >= size {
		return 0, 0, fmt.Errorf("invalid pixel coordinates x=%d, y=%d size=%d", px, py, size)
	}

	n := math.Exp2(float64(t.Z))

	worldX := (float64(t.X) + (float64(px)+0.5)/float64(size)) / n
	worldY := (float64(t.Y) + (float64(py)+0.5)/float64(size)) / n
	longitude := WorldXToLongitude(worldX)
	latitude := WorldYToLatitude(worldY)

	return longitude, latitude, nil
}

func (b Bounds) Validate() error {
	if math.IsNaN(b.West) ||
		math.IsNaN(b.East) ||
		math.IsNaN(b.North) ||
		math.IsNaN(b.South) {

		return fmt.Errorf("%w: NaN coordinate", ErrInvalidBounds)
	}

	if b.West < -180 ||
		b.East > 180 ||
		b.South < -90 ||
		b.North > 90 {

		return fmt.Errorf(
			"%w: coordinates out of range",
			ErrInvalidBounds,
		)
	}

	if b.West >= b.East {
		return fmt.Errorf(
			"%w: west must be less than east",
			ErrInvalidBounds,
		)
	}

	if b.South >= b.North {
		return fmt.Errorf(
			"%w: south must be less than north",
			ErrInvalidBounds,
		)
	}

	if b.South >= MaxMercatorLatitude ||
		b.North <= -MaxMercatorLatitude {

		return fmt.Errorf(
			"%w: bounds outside Web Mercator",
			ErrInvalidBounds,
		)
	}

	return nil
}
