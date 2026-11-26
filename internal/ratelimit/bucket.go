// Package ratelimit — ограничение частоты попыток авторизации по алгоритму token bucket.
package ratelimit

import "time"

type rule struct {
	capacity float64
	rate     float64
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newRule(limit int, interval time.Duration) rule {
	return rule{
		capacity: float64(limit),
		rate:     float64(limit) / interval.Seconds(),
	}
}

func newBucket(r rule, now time.Time) *bucket {
	return &bucket{
		tokens: r.capacity,
		last:   now,
	}
}

func (b *bucket) refill(now time.Time, r rule) {
	elapsed := now.Sub(b.last)
	if elapsed <= 0 {
		return
	}

	b.tokens += elapsed.Seconds() * r.rate

	b.tokens = min(b.tokens, r.capacity)

	b.last = now
}

func (b *bucket) available() bool {
	return b.tokens >= 1
}

func (b *bucket) take() {
	b.tokens--
}
