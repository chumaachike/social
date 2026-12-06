package ratelimiter

import (
	"sync"
	"time"
)

type windowQueue struct {
	mu    sync.Mutex
	items []time.Time
}

type SlidingWindowRateLimiter struct {
	clients  map[string]*windowQueue
	duration time.Duration
	mu       sync.RWMutex
	limit    int
}

func NewSlidingWindowRateLimiter(limit int, duration time.Duration) *SlidingWindowRateLimiter {
	return &SlidingWindowRateLimiter{
		clients:  make(map[string]*windowQueue),
		duration: duration,
		limit:    limit,
	}
}

func (rl *SlidingWindowRateLimiter) getWindow(ip string) *windowQueue {
	rl.mu.RLock()
	window, exists := rl.clients[ip]
	rl.mu.RUnlock()

	if exists {
		return window
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	// Check again after acquiring the write lock
	window, exists = rl.clients[ip]

	if !exists {
		window = &windowQueue{
			items: make([]time.Time, 0),
		}
		rl.clients[ip] = window
	}
	return window
}

func (rl *SlidingWindowRateLimiter) Allow(ip string) (bool, time.Duration) {
	window := rl.getWindow(ip)
	window.mu.Lock()
	defer window.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-rl.duration)

	i := 0
	for i < len(window.items) && !window.items[i].After(cutoff) {
		i++
	}

	// Remove expired timestamps
	window.items = window.items[i:]

	// Check whether the client has exceeded the limit.
	if len(window.items) >= rl.limit {
		retryAfter := window.items[0].Add(rl.duration).Sub(now)
		return false, retryAfter
	}
	window.items = append(window.items, now)
	return true, 0
}
