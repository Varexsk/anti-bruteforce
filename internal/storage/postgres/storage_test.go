package postgres

import (
	"context"
	"net/netip"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/varexsk/anti-bruteforce/internal/storage"
)

const dsnEnv = "TEST_DSN"

const (
	subnetA = "192.1.1.0/25"
	subnetB = "10.0.0.0/8"
)

var prefix = netip.MustParsePrefix

func newStorage(t *testing.T) *Storage {
	t.Helper()

	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("%s is not set, skipping postgres storage tests", dsnEnv)
	}

	ctx := context.Background()
	s := New(dsn)
	require.NoError(t, s.Connect(ctx))
	t.Cleanup(s.Close)

	_, err := s.pool.Exec(ctx, "TRUNCATE subnets")
	require.NoError(t, err)
	return s
}

func TestConnectInvalidDSN(t *testing.T) {
	err := New("not a dsn").Connect(context.Background())
	require.Error(t, err)
}

func TestConnectFailsWhenPingFails(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	s := New("postgres://user:pass@127.0.0.1:5432/db")
	require.ErrorIs(t, s.Connect(ctx), context.Canceled)
	require.Nil(t, s.pool, "pool must not be kept after failed ping")
}

func TestNotConnected(t *testing.T) {
	ctx := context.Background()
	s := New("postgres://unused")

	_, err := s.Add(ctx, storage.White, prefix(subnetA))
	require.ErrorIs(t, err, ErrNotConnected)

	_, err = s.Remove(ctx, storage.White, prefix(subnetA))
	require.ErrorIs(t, err, ErrNotConnected)

	_, err = s.List(ctx, storage.White)
	require.ErrorIs(t, err, ErrNotConnected)

	require.NotPanics(t, s.Close)
}

func TestAdd(t *testing.T) {
	s := newStorage(t)
	ctx := context.Background()

	added, err := s.Add(ctx, storage.White, prefix(subnetA))
	require.NoError(t, err)
	require.True(t, added)

	added, err = s.Add(ctx, storage.White, prefix(subnetA))
	require.NoError(t, err, "duplicate is not an error")
	require.False(t, added)
}

func TestAddNormalizes(t *testing.T) {
	s := newStorage(t)
	ctx := context.Background()

	added, err := s.Add(ctx, storage.Black, prefix("192.1.1.5/25"))
	require.NoError(t, err)
	require.True(t, added)

	got, err := s.List(ctx, storage.Black)
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{prefix(subnetA)}, got)
}

func TestSameSubnetInBothLists(t *testing.T) {
	s := newStorage(t)
	ctx := context.Background()

	added, err := s.Add(ctx, storage.White, prefix(subnetA))
	require.NoError(t, err)
	require.True(t, added)

	added, err = s.Add(ctx, storage.Black, prefix(subnetA))
	require.NoError(t, err)
	require.True(t, added, "primary key is (list, subnet)")
}

func TestRemove(t *testing.T) {
	s := newStorage(t)
	ctx := context.Background()

	_, err := s.Add(ctx, storage.White, prefix(subnetA))
	require.NoError(t, err)

	removed, err := s.Remove(ctx, storage.White, prefix(subnetA))
	require.NoError(t, err)
	require.True(t, removed)

	got, err := s.List(ctx, storage.White)
	require.NoError(t, err)
	require.Empty(t, got)

	removed, err = s.Remove(ctx, storage.White, prefix(subnetA))
	require.NoError(t, err, "removing missing subnet is not an error")
	require.False(t, removed)
}

func TestRemoveFromOtherList(t *testing.T) {
	s := newStorage(t)
	ctx := context.Background()

	_, err := s.Add(ctx, storage.White, prefix(subnetA))
	require.NoError(t, err)

	removed, err := s.Remove(ctx, storage.Black, prefix(subnetA))
	require.NoError(t, err)
	require.False(t, removed)

	got, err := s.List(ctx, storage.White)
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{prefix(subnetA)}, got)
}

func TestRemoveIsExact(t *testing.T) {
	s := newStorage(t)
	ctx := context.Background()

	_, err := s.Add(ctx, storage.Black, prefix(subnetB))
	require.NoError(t, err)

	removed, err := s.Remove(ctx, storage.Black, prefix("10.1.0.0/16"))
	require.NoError(t, err)
	require.False(t, removed)
}

func TestList(t *testing.T) {
	s := newStorage(t)
	ctx := context.Background()

	for _, p := range []string{subnetA, subnetB, "10.0.0.1/32"} {
		_, err := s.Add(ctx, storage.Black, prefix(p))
		require.NoError(t, err)
	}
	_, err := s.Add(ctx, storage.White, prefix("172.16.0.0/12"))
	require.NoError(t, err)

	got, err := s.List(ctx, storage.Black)
	require.NoError(t, err)
	require.ElementsMatch(t, []netip.Prefix{prefix(subnetA), prefix(subnetB), prefix("10.0.0.1/32")}, got)

	got, err = s.List(ctx, storage.White)
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{prefix("172.16.0.0/12")}, got)
}

func TestListEmpty(t *testing.T) {
	s := newStorage(t)

	got, err := s.List(context.Background(), storage.White)
	require.NoError(t, err)
	require.Empty(t, got)
}
