package ratelimit

import (
	"sync"
	"time"
)

// FailureBackoff counts consecutive failed attempts on one authenticator and
// locks it with an exponentially growing delay, the shape NIST SP 800-63B
// §5.2.2 describes: at most 100 consecutive failures, backoff from 30 seconds
// up to an hour. Key on the authenticator (the code, the account), never on the
// caller -- the caller is the thing an attacker can cheaply change.
//
// Like Limiter it is process-local and loses state on restart. That is
// acceptable for a single api replica; a multi-replica deployment needs shared
// state, and until then the per-code budget below is nominal, not enforced.
type FailureBackoff struct {
	mu          sync.Mutex
	threshold   int
	maxAttempts int
	base        time.Duration
	maxDelay    time.Duration
	states      map[string]*backoffState
	maxKeys     int

	// now is a seam for tests to move the clock without sleeping.
	now func() time.Time
}

type backoffState struct {
	failures int
	until    time.Time
}

// NewFailureBackoff locks a key once it has `threshold` consecutive failures,
// doubling from `base` up to `maxDelay`, and stops counting at `maxAttempts`
// while keeping the lock alive. `maxKeys` bounds memory: keys are
// attacker-influenceable, so an unbounded map is a memory-exhaustion bug.
func NewFailureBackoff(threshold, maxAttempts int, base, maxDelay time.Duration, maxKeys int) *FailureBackoff {
	if threshold < 1 {
		threshold = 1
	}
	if maxAttempts < threshold {
		maxAttempts = threshold
	}
	if base <= 0 {
		base = 30 * time.Second
	}
	if maxDelay < base {
		maxDelay = base
	}
	if maxKeys < 1 {
		maxKeys = 10000
	}
	return &FailureBackoff{
		threshold: threshold, maxAttempts: maxAttempts,
		base: base, maxDelay: maxDelay,
		states: map[string]*backoffState{}, maxKeys: maxKeys,
		now: time.Now,
	}
}

// Locked reports whether key is inside a backoff window. It records nothing.
func (f *FailureBackoff) Locked(key string) bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.states[key]
	return st != nil && f.now().Before(st.until)
}

// RetryAfter is how long Locked will keep reporting true; zero when free.
func (f *FailureBackoff) RetryAfter(key string) time.Duration {
	if f == nil {
		return 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.states[key]
	if st == nil {
		return 0
	}
	if d := st.until.Sub(f.now()); d > 0 {
		return d
	}
	return 0
}

// Record notes one failed attempt. A success must call Reset, or the counter
// never stops growing and the key becomes permanently locked.
func (f *FailureBackoff) Record(key string) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	st := f.states[key]
	if st == nil {
		if len(f.states) >= f.maxKeys {
			f.evictLocked(now)
		}
		st = &backoffState{}
		f.states[key] = st
	}
	if st.failures < f.maxAttempts {
		st.failures++
	}
	if st.failures >= f.threshold {
		st.until = now.Add(f.delayFor(st.failures - f.threshold))
	}
}

// Reset clears a key after a successful authentication.
func (f *FailureBackoff) Reset(key string) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.states, key)
}

// delayFor is base * 2^(failures past the threshold), capped at maxDelay. The
// shift is clamped before multiplying so a long-running key cannot overflow.
func (f *FailureBackoff) delayFor(over int) time.Duration {
	d := f.base
	for i := 0; i < over && d < f.maxDelay; i++ {
		d *= 2
	}
	if d > f.maxDelay {
		return f.maxDelay
	}
	return d
}

// evictLocked frees space by dropping expired keys first, then an arbitrary
// selection until the map is back under half capacity. Evicting can hand a
// locked authenticator back to an attacker sooner than the schedule promised,
// which is still better than the process being OOM-killed and rejecting everyone.
func (f *FailureBackoff) evictLocked(now time.Time) {
	for k, st := range f.states {
		if now.After(st.until) {
			delete(f.states, k)
		}
	}
	for k := range f.states {
		if len(f.states) <= f.maxKeys/2 {
			return
		}
		delete(f.states, k)
	}
}
