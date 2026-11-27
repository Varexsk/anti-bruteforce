package ratelimit

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newTestLimiter(t *testing.T) (*Limiter, *time.Time) {
	t.Helper()
	l := New(Config{Login: 2, Password: 3, IP: 4, Interval: time.Minute})

	cur := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return cur }
	return l, &cur
}

func TestNewUsesRealClock(t *testing.T) {
	l := New(Config{Login: 1, Password: 1, IP: 1, Interval: time.Minute})

	require.True(t, l.Allow("user", "pass", "10.0.0.1"))
	require.False(t, l.Allow("user", "pass", "10.0.0.1"))
}

func TestLimiterLoginLimit(t *testing.T) {
	l, _ := newTestLimiter(t)

	require.True(t, l.Allow("user", "p1", "10.0.0.1"))
	require.True(t, l.Allow("user", "p2", "10.0.0.2"))
	require.False(t, l.Allow("user", "p3", "10.0.0.3"))
}

func TestLimiterPasswordLimit(t *testing.T) {
	l, _ := newTestLimiter(t)

	require.True(t, l.Allow("u1", "secret", "10.0.0.1"))
	require.True(t, l.Allow("u2", "secret", "10.0.0.2"))
	require.True(t, l.Allow("u3", "secret", "10.0.0.3"))
	require.False(t, l.Allow("u4", "secret", "10.0.0.4"))
}

func TestLimiterIPLimit(t *testing.T) {
	l, _ := newTestLimiter(t)
	for i := range 4 {
		require.True(t, l.Allow(fmt.Sprintf("u%d", i), fmt.Sprintf("p%d", i), "10.0.0.1"))
	}
	require.False(t, l.Allow("u5", "p5", "10.0.0.1"))
}

func TestLimiterRejectedAttemptDoesNotSpendOtherLimits(t *testing.T) {
	l, _ := newTestLimiter(t)
	require.True(t, l.Allow("a", "p1", "10.0.0.1"))
	require.True(t, l.Allow("a", "p2", "10.0.0.1"))

	require.False(t, l.Allow("a", "p3", "10.0.0.1"))

	require.True(t, l.Allow("b", "p4", "10.0.0.1"))
	require.True(t, l.Allow("c", "p5", "10.0.0.1"))
	require.False(t, l.Allow("d", "p6", "10.0.0.1"))
}

func TestLimiterRefill(t *testing.T) {
	l, cur := newTestLimiter(t)

	require.True(t, l.Allow("user", "p1", "10.0.0.1"))
	require.True(t, l.Allow("user", "p2", "10.0.0.2"))
	require.False(t, l.Allow("user", "p3", "10.0.0.3"))

	*cur = cur.Add(29 * time.Second)
	require.False(t, l.Allow("user", "p4", "10.0.0.4"))

	*cur = cur.Add(time.Second)
	require.True(t, l.Allow("user", "p5", "10.0.0.5"))
	require.False(t, l.Allow("user", "p6", "10.0.0.6"))
}

func TestLimiterKeysAreIndependent(t *testing.T) {
	l, _ := newTestLimiter(t)

	require.True(t, l.Allow("alice", "p1", "10.0.0.1"))
	require.True(t, l.Allow("alice", "p2", "10.0.0.2"))
	require.False(t, l.Allow("alice", "p3", "10.0.0.3"))

	require.True(t, l.Allow("bob", "p4", "10.0.0.4"))
}

func TestLimiterResetLogin(t *testing.T) {
	l, _ := newTestLimiter(t)

	require.True(t, l.Allow("user", "p1", "10.0.0.1"))
	require.True(t, l.Allow("user", "p2", "10.0.0.1"))
	require.False(t, l.Allow("user", "p3", "10.0.0.1"))

	l.Reset("user", "")
	require.True(t, l.Allow("user", "p4", "10.0.0.1"))

	require.True(t, l.Allow("other", "p5", "10.0.0.1"))
	require.False(t, l.Allow("another", "p6", "10.0.0.1"))
}

func TestLimiterResetIP(t *testing.T) {
	l, _ := newTestLimiter(t)

	for i := range 4 {
		require.True(t, l.Allow(fmt.Sprintf("u%d", i), fmt.Sprintf("p%d", i), "10.0.0.1"))
	}
	require.False(t, l.Allow("u5", "p5", "10.0.0.1"))

	l.Reset("", "10.0.0.1")
	require.True(t, l.Allow("u6", "p6", "10.0.0.1"))
}

func TestLimiterResetDoesNotResetPassword(t *testing.T) {
	l, _ := newTestLimiter(t)

	require.True(t, l.Allow("u1", "secret", "10.0.0.1"))
	require.True(t, l.Allow("u2", "secret", "10.0.0.2"))
	require.True(t, l.Allow("u3", "secret", "10.0.0.3"))
	require.False(t, l.Allow("u4", "secret", "10.0.0.4"))

	l.Reset("u4", "10.0.0.4")
	require.False(t, l.Allow("u4", "secret", "10.0.0.4"))
}

func TestLimiterResetWithEmptyArgsDoesNothing(t *testing.T) {
	l, _ := newTestLimiter(t)

	require.True(t, l.Allow("user", "p1", "10.0.0.1"))
	require.True(t, l.Allow("user", "p2", "10.0.0.2"))

	l.Reset("", "")
	require.False(t, l.Allow("user", "p3", "10.0.0.3"))
}

func TestLimiterCleanup(t *testing.T) {
	l, cur := newTestLimiter(t)

	require.True(t, l.Allow("spent", "pass", "10.0.0.1"))
	l.logins.get("idle", *cur)

	l.Cleanup()
	require.Len(t, l.logins.buckets, 1)
	require.Contains(t, l.logins.buckets, "spent")

	*cur = cur.Add(30 * time.Second)
	l.Cleanup()
	require.Empty(t, l.logins.buckets)
	require.Empty(t, l.passwords.buckets)
	require.Empty(t, l.ips.buckets)
}

func TestLimiterPasswordIsNotStoredInPlainText(t *testing.T) {
	l, _ := newTestLimiter(t)

	require.True(t, l.Allow("user", "secret", "10.0.0.1"))

	require.NotContains(t, l.passwords.buckets, "secret")
	require.Contains(t, l.passwords.buckets, hashPassword("secret"))
}

func TestLimiterConcurrent(t *testing.T) {
	l, _ := newTestLimiter(t)

	var (
		wg      sync.WaitGroup
		allowed atomic.Int64
	)
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Allow("user", fmt.Sprintf("p%d", i), fmt.Sprintf("10.0.0.%d", i)) {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()

	require.Equal(t, int64(2), allowed.Load())
}

func TestRunCleanup(t *testing.T) {
	l, cur := newTestLimiter(t)
	l.logins.get("idle", *cur)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		l.RunCleanup(ctx, time.Millisecond)
		close(done)
	}()

	require.Eventually(t, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return len(l.logins.buckets) == 0
	}, time.Second, time.Millisecond)

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunCleanup did not stop after context cancel")
	}
}
