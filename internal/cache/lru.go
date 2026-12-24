// Package cache provides a byte-budgeted LRU for immutable values.
package cache

import (
	"container/list"
	"sync"
)

type item[K comparable, V any] struct {
	key   K
	value V
	cost  int64
	err   error
	ready chan struct{}
}
type LRU[K comparable, V any] struct {
	mu                             sync.Mutex
	hits, misses, waits, evictions uint64
	budget, used                   int64
	order                          list.List
	items                          map[K]*list.Element
	pending                        map[K]*item[K, V]
}

func New[K comparable, V any](budget int64) *LRU[K, V] {
	return &LRU[K, V]{budget: budget, items: make(map[K]*list.Element), pending: make(map[K]*item[K, V])}
}

// Get coalesces concurrent loads. Errors and oversized values are never retained.
// The caller must not mutate returned values or recursively load the same key.
func (c *LRU[K, V]) Get(key K, load func() (V, int64, error)) (V, error) {
	if c.budget <= 0 {
		v, _, err := load()
		return v, err
	}
	c.mu.Lock()
	if e := c.items[key]; e != nil {
		c.hits++
		c.order.MoveToFront(e)
		v := e.Value.(*item[K, V]).value
		c.mu.Unlock()
		return v, nil
	}
	if p := c.pending[key]; p != nil {
		c.waits++
		c.mu.Unlock()
		<-p.ready
		return p.value, p.err
	}
	c.misses++
	p := &item[K, V]{key: key, ready: make(chan struct{})}
	c.pending[key] = p
	c.mu.Unlock()
	p.value, p.cost, p.err = load()
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pending, key)
	close(p.ready)
	if p.err == nil && p.cost > 0 && p.cost <= c.budget {
		for c.used > c.budget-p.cost {
			c.evictions++
			old := c.order.Remove(c.order.Back()).(*item[K, V])
			delete(c.items, old.key)
			c.used -= old.cost
		}
		c.items[key] = c.order.PushFront(p)
		c.used += p.cost
	}
	return p.value, p.err
}

type Stats struct {
	Hits, Misses, Waits, Evictions uint64
	Bytes                          int64
}

func (c *LRU[K, V]) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Stats{c.hits, c.misses, c.waits, c.evictions, c.used}
}
