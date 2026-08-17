// Package ratelimit is a process-local sliding window used on public auth routes.
package ratelimit

import (
	"sync"
	"time"
)

// Limiter is a coarse in-memory limiter (per process). Fine for a single VPS.
type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string][]time.Time
}

// New returns a limiter allowing `limit` events per window per key.
func New(limit int, window time.Duration) *Limiter {
	if limit < 1 {
		limit = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	return &Limiter{limit: limit, window: window, buckets: map[string][]time.Time{}}
}

// Allow reports whether key may proceed.
func (r *Limiter) Allow(key string) bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	cut := now.Add(-r.window)
	kept := r.buckets[key][:0]
	for _, t := range r.buckets[key] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.limit {
		r.buckets[key] = kept
		return false
	}
	r.buckets[key] = append(kept, now)
	return true
}

// Locked reports whether key is already at the limit (does not consume a slot).
func (r *Limiter) Locked(key string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	cut := now.Add(-r.window)
	n := 0
	for _, t := range r.buckets[key] {
		if t.After(cut) {
			n++
		}
	}
	return n >= r.limit
}

// Record consumes a slot (use on failed auth).
func (r *Limiter) Record(key string) {
	r.Allow(key)
}
