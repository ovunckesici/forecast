package resolver

import (
	"context"
	"forecast/internal/catalog"
	"forecast/internal/tile"
	"sort"
	"time"
)

type Resolver struct {
	Catalog               *catalog.Catalog
	Tolerance, StaleAfter time.Duration
}

func (r Resolver) Stale(a catalog.Archive, now time.Time) bool { return now.Sub(a.Run) > r.StaleAfter }

func (r Resolver) Candidates(ctx context.Context, at, now time.Time, xyz *tile.XYZ) ([]catalog.Archive, error) {
	list, err := r.Catalog.Range(ctx, at.Add(-r.Tolerance).Unix(), at.Add(r.Tolerance).Unix())
	if err != nil {
		return nil, err
	}
	matches := list[:0]
	for _, a := range list {
		if xyz != nil {
			maxZ := a.MaxZoom
			if a.Global() {
				maxZ = max(6, maxZ)
			}
			if xyz.Z < a.MinZoom || xyz.Z > maxZ {
				continue
			}
			coverage, err := tile.CalculateCoverage(a.Bounds, xyz.Z)
			if err != nil {
				return nil, err
			}
			if !coverage.Contains(*xyz) {
				continue
			}
		}
		matches = append(matches, a)
	}
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		da, db := a.Valid.Sub(at).Abs(), b.Valid.Sub(at).Abs()
		if da != db {
			return da < db
		}
		if !a.Valid.Equal(b.Valid) {
			return a.Valid.Before(b.Valid)
		}
		if r.Stale(a, now) != r.Stale(b, now) {
			return !r.Stale(a, now)
		}
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		if !a.Run.Equal(b.Run) {
			return a.Run.After(b.Run)
		}
		if a.Global() != b.Global() {
			return !a.Global()
		}
		return a.MaxZoom > b.MaxZoom
	})
	return matches, nil
}
