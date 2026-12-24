package cache

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestLRUBudget(t *testing.T) {
	c := New[string, int](5)
	calls := 0
	get := func(k string, cost int64) int {
		v, err := c.Get(k, func() (int, int64, error) { calls++; return calls, cost, nil })
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if get("a", 2) != 1 || get("b", 3) != 2 || get("a", 2) != 1 || get("c", 3) != 3 || get("b", 3) != 4 {
		t.Fatal("wrong LRU order")
	}
	if get("large", 6) == get("large", 6) || c.used > 5 {
		t.Fatal("oversize retained")
	}
	_, err := c.Get("bad", func() (int, int64, error) { return 0, 1, errors.New("broken") })
	if err == nil || get("bad", 1) == 0 {
		t.Fatal("cached failure")
	}
	disabled := New[int, int](0)
	for i := range 2 {
		v, _ := disabled.Get(1, func() (int, int64, error) { return i, 1, nil })
		if v != i {
			t.Fatal("disabled cache hit")
		}
	}
}
func TestConcurrentLoad(t *testing.T) {
	c := New[int, int](100)
	var calls atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 64 {
		wg.Go(func() {
			<-start
			v, err := c.Get(1, func() (int, int64, error) { calls.Add(1); return 42, 1, nil })
			if v != 42 || err != nil {
				t.Error(v, err)
			}
		})
	}
	close(start)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
}
