package security

import (
	"sync"
	"time"
)

// RateLimiter محدودکننده نرخ per-user با الگوریتم Token Bucket.
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64
	burst   int
}

type bucket struct {
	tokens float64
	last   time.Time
}

func NewRateLimiter(rate float64, burst int) *RateLimiter {
	return &RateLimiter{
		buckets: make(map[string]*bucket),
		rate:    rate,
		burst:   burst,
	}
}

// Allow بررسی می‌کند آیا کاربر می‌تواند پیام بعدی را بفرستد.
func (r *RateLimiter) Allow(userID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	b, ok := r.buckets[userID]
	if !ok {
		r.buckets[userID] = &bucket{tokens: float64(r.burst - 1), last: now}
		return true
	}
	elapsed := now.Sub(b.last).Seconds()
	b.tokens += elapsed * r.rate
	if b.tokens > float64(r.burst) {
		b.tokens = float64(r.burst)
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Cleanup حافظه‌ی کاربر را آزاد می‌کند (در MatchLeave فراخوانی شود).
func (r *RateLimiter) Cleanup(userID string) {
	r.mu.Lock()
	delete(r.buckets, userID)
	r.mu.Unlock()
}
