package rate

import (
	"sync"
	"time"
)

// Limiter provides a simple token bucket style rate limiter scaffold.
type Limiter struct {
	limit  int
	window time.Duration

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	count     int
	resetTime time.Time
}

// New constructs a limiter with the provided rate/window configuration.
func New(limit int, window time.Duration) *Limiter {
	return &Limiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string]*bucket),
	}
}
