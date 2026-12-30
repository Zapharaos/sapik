package auth

import (
	"sync"
	"time"
)

// Limiter allows a number of attempts per key (an IP address, an email...)
// within a sliding window, to slow down password guessing.
type Limiter struct {
	max    int
	window time.Duration

	mu    sync.Mutex
	hits  map[string][]time.Time
	clean time.Time
}

// NewLimiter allows max attempts per key within window.
func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, hits: map[string][]time.Time{}}
}

// Allow records an attempt and tells whether it is within the limit.
func (l *Limiter) Allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	// Forget idle keys now and then.
	if now.Sub(l.clean) > l.window {
		for k, hits := range l.hits {
			if len(hits) == 0 || now.Sub(hits[len(hits)-1]) > l.window {
				delete(l.hits, k)
			}
		}
		l.clean = now
	}

	recent := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.max {
		l.hits[key] = recent
		return false
	}
	l.hits[key] = append(recent, now)
	return true
}
