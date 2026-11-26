package ratelimit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBucket(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r := newRule(10, time.Minute)

	tests := []struct {
		name    string
		spent   int
		elapsed time.Duration
		want    int
	}{
		{name: "new bucket allows full capacity", spent: 0, elapsed: 0, want: 10},
		{name: "half refill interval is not enough", spent: 10, elapsed: 3 * time.Second, want: 0},
		{name: "one refill interval restores one token", spent: 10, elapsed: 6 * time.Second, want: 1},
		{name: "long idle does not exceed capacity", spent: 10, elapsed: time.Hour, want: 10},
		{name: "clock going backwards does not take tokens", spent: 9, elapsed: -6 * time.Second, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBucket(r, start)
			for range tt.spent {
				b.take()
			}

			b.refill(start.Add(tt.elapsed), r)

			require.Equal(t, tt.want, countAllowed(b))
		})
	}
}

func countAllowed(b *bucket) int {
	n := 0
	for b.available() && n < 1000 {
		b.take()
		n++
	}
	return n
}

func TestNewRule(t *testing.T) {
	r := newRule(10, time.Minute)
	require.InDelta(t, 10.0, r.capacity, 1e-9)
	require.InDelta(t, 1.0/6, r.rate, 1e-9)
}
