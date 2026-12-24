package catalog

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"
)

// The published slice is immutable. Resolvers sort and filter private copies.
type index struct{ rows []Archive }

func (c *Catalog) load(ctx context.Context, force bool) (*index, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.snapshot.Load(); !force && old != nil {
		return old, nil
	}
	rows, err := c.query(ctx, math.MinInt64, math.MaxInt64)
	if err != nil {
		if ctx.Err() == nil {
			c.failures.Add(1)
		}
		return nil, err
	}
	next := &index{rows: rows}
	c.snapshot.Store(next)
	c.loads.Add(1)
	return next, nil
}

// Refresh swaps the index only after a successful consistent SQLite read.
func (c *Catalog) Refresh(ctx context.Context) error {
	_, err := c.load(ctx, true)
	return err
}

// Watch keeps independent publisher commits visible to a long-running server.
func (c *Catalog) Watch(interval time.Duration) func() {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = c.Refresh(ctx) // keep last successful snapshot; errors are counted
			}
		}
	})
	return func() { cancel(); wg.Wait() }
}

func (c *Catalog) Range(ctx context.Context, start, end int64) ([]Archive, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if end < start {
		return nil, nil
	}
	idx := c.snapshot.Load()
	if idx == nil {
		var err error
		idx, err = c.load(ctx, false)
		if err != nil {
			return nil, err
		}
	}
	rows := idx.rows
	lo := sort.Search(len(rows), func(i int) bool { return rows[i].Valid.Unix() >= start })
	hi := sort.Search(len(rows), func(i int) bool { return rows[i].Valid.Unix() > end })
	return append([]Archive(nil), rows[lo:hi]...), nil
}

func (c *Catalog) Stats() (archives int, loads, failures uint64) {
	if idx := c.snapshot.Load(); idx != nil {
		archives = len(idx.rows)
	}
	return archives, c.loads.Load(), c.failures.Load()
}

// Ready accepts an empty catalog before the first delivery.
func (c *Catalog) Ready(ctx context.Context) error {
	var one int
	return c.db.QueryRowContext(ctx, "SELECT count(*) FROM (SELECT 1 FROM archives LIMIT 1)").Scan(&one)
}
