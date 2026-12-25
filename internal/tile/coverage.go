package tile

import (
	"fmt"
	"math"
)

type TileRange struct {
	Zoom int
	MinX int
	MaxX int
	MinY int
	MaxY int
}

func (r TileRange) Width() int {
	if r.MaxX < r.MinX {
		return 0
	}

	return r.MaxX - r.MinX + 1
}

func (r TileRange) Height() int {
	if r.MaxY < r.MinY {
		return 0
	}

	return r.MaxY - r.MinY + 1
}

func (r TileRange) Count() int64 {
	return int64(r.Width()) * int64(r.Height())
}

func (r TileRange) Contains(xyz XYZ) bool {
	return xyz.Z == r.Zoom &&
		xyz.X >= r.MinX && xyz.X <= r.MaxX &&
		xyz.Y >= r.MinY && xyz.Y <= r.MaxY
}

func CalculateCoverage(bounds Bounds, zoom int) (TileRange, error) {
	if zoom < 0 || zoom > MaxZoom {
		return TileRange{}, fmt.Errorf("%w: %d", ErrInvalidZoom, zoom)
	}

	if err := bounds.Validate(); err != nil {
		return TileRange{}, err
	}

	tileCount := math.Exp2(float64(zoom))
	n := int(tileCount)

	minX := int(math.Floor(LongitudeToWorldX(bounds.West) * tileCount))
	maxX := int(math.Ceil(LongitudeToWorldX(bounds.East)*tileCount)) - 1
	minY := int(math.Floor(LatitudeToWorldY(bounds.North) * tileCount))
	maxY := int(math.Ceil(LatitudeToWorldY(bounds.South)*tileCount)) - 1

	return TileRange{
		Zoom: zoom,
		MinX: max(0, min(n-1, minX)),
		MaxX: max(0, min(n-1, maxX)),
		MinY: max(0, min(n-1, minY)),
		MaxY: max(0, min(n-1, maxY)),
	}, nil
}

func CalculatePyramidCoverage(bounds Bounds, minZoom, maxZoom int) ([]TileRange, error) {
	if minZoom < 0 || maxZoom > MaxZoom || minZoom > maxZoom {
		return nil, fmt.Errorf(
			"%w: min zoom %d, max zoom %d",
			ErrInvalidZoomRange,
			minZoom,
			maxZoom,
		)
	}

	if err := bounds.Validate(); err != nil {
		return nil, err
	}

	ranges := make([]TileRange, 0, maxZoom-minZoom+1)
	for zoom := minZoom; zoom <= maxZoom; zoom++ {
		coverage, err := CalculateCoverage(bounds, zoom)
		if err != nil {
			return nil, err
		}

		ranges = append(ranges, coverage)
	}

	return ranges, nil
}

func CountTiles(ranges []TileRange) int64 {
	var count int64
	for _, r := range ranges {
		count += r.Count()
	}

	return count
}
