// Package cache is a small in-memory TTL cache with per-key request
// coalescing, so concurrent checks of one host make one connection burst.
package cache

import (
	"sync"
	"time"
)

type entry[V any] struct {
	val    V
	stored time.Time
}

type call[V any] struct {
	done   chan struct{}
	val    V
	stored time.Time
}

// Cache maps keys to values that expire after TTL. It is safe for concurrent use.
type Cache[V any] struct {
	ttl time.Duration
	Now func() time.Time // replaceable in tests

	mu        sync.Mutex
	items     map[string]entry[V]
	inflight  map[string]*call[V]
	lastSweep time.Time
}

// New returns an empty cache whose entries live for ttl.
func New[V any](ttl time.Duration) *Cache[V] {
	return &Cache[V]{
		ttl:      ttl,
		Now:      time.Now,
		items:    make(map[string]entry[V]),
		inflight: make(map[string]*call[V]),
	}
}

// Get returns the value for key and when it was stored, if it hasn't expired.
func (c *Cache[V]) Get(key string) (V, time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.getLocked(key)
}

func (c *Cache[V]) getLocked(key string) (V, time.Time, bool) {
	e, ok := c.items[key]
	if !ok || c.Now().Sub(e.stored) >= c.ttl {
		var zero V
		return zero, time.Time{}, false
	}
	return e.val, e.stored, true
}

// Do returns the cached value for key, or calls fn to produce it. Concurrent
// callers for the same key share one fn call. The value is stored only if fn
// returns store == true. hit reports whether the value came from the cache
// (including from another caller's in-flight fn).
func (c *Cache[V]) Do(key string, fn func() (val V, store bool)) (val V, stored time.Time, hit bool) {
	c.mu.Lock()
	if v, at, ok := c.getLocked(key); ok {
		c.mu.Unlock()
		return v, at, true
	}
	if cl, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-cl.done
		return cl.val, cl.stored, true
	}
	cl := &call[V]{done: make(chan struct{})}
	c.inflight[key] = cl
	c.mu.Unlock()

	v, store := fn()
	now := c.Now()

	c.mu.Lock()
	cl.val, cl.stored = v, now
	if store {
		c.items[key] = entry[V]{val: v, stored: now}
	}
	delete(c.inflight, key)
	c.sweepLocked(now)
	c.mu.Unlock()
	close(cl.done)
	return v, now, false
}

// sweepLocked drops expired entries at most once per TTL.
func (c *Cache[V]) sweepLocked(now time.Time) {
	if now.Sub(c.lastSweep) < c.ttl {
		return
	}
	c.lastSweep = now
	for k, e := range c.items {
		if now.Sub(e.stored) >= c.ttl {
			delete(c.items, k)
		}
	}
}

// Len returns the number of stored entries, including expired ones not yet swept.
func (c *Cache[V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}
