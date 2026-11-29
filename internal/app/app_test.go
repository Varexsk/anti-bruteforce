package app

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/varexsk/anti-bruteforce/internal/ratelimit"
	"github.com/varexsk/anti-bruteforce/internal/storage"
	"github.com/varexsk/anti-bruteforce/internal/storage/postgres"
)

var (
	_ Storage = (*postgres.Storage)(nil)
	_ Limiter = (*ratelimit.Limiter)(nil)
)

const (
	login    = "user"
	password = "secret"
	clientIP = "10.0.0.1"
	subnet   = "10.0.0.0/8"
	garbage  = "abc"
)

var errDB = errors.New("db is down")

type fakeStorage struct {
	data map[storage.ListType]map[netip.Prefix]struct{}
	err  error
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{data: map[storage.ListType]map[netip.Prefix]struct{}{
		storage.White: {},
		storage.Black: {},
	}}
}

func (s *fakeStorage) Add(_ context.Context, list storage.ListType, p netip.Prefix) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	if _, ok := s.data[list][p]; ok {
		return false, nil
	}
	s.data[list][p] = struct{}{}
	return true, nil
}

func (s *fakeStorage) Remove(_ context.Context, list storage.ListType, p netip.Prefix) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	if _, ok := s.data[list][p]; !ok {
		return false, nil
	}
	delete(s.data[list], p)
	return true, nil
}

func (s *fakeStorage) List(_ context.Context, list storage.ListType) ([]netip.Prefix, error) {
	if s.err != nil {
		return nil, s.err
	}
	res := make([]netip.Prefix, 0, len(s.data[list]))
	for p := range s.data[list] {
		res = append(res, p)
	}
	return res, nil
}

type fakeLimiter struct {
	allow      bool
	allowCalls []string
	resetCalls [][2]string
}

func (l *fakeLimiter) Allow(_, _, ip string) bool {
	l.allowCalls = append(l.allowCalls, ip)
	return l.allow
}

func (l *fakeLimiter) Reset(login, ip string) {
	l.resetCalls = append(l.resetCalls, [2]string{login, ip})
}

func newTestApp(t *testing.T) (*App, *fakeStorage, *fakeLimiter) {
	t.Helper()
	st := newFakeStorage()
	lim := &fakeLimiter{allow: true}
	return New(st, lim), st, lim
}

func TestCheckInvalidRequest(t *testing.T) {
	tests := []struct {
		name                string
		login, password, ip string
	}{
		{name: "empty login", login: "", password: password, ip: clientIP},
		{name: "empty password", login: login, password: "", ip: clientIP},
		{name: "empty ip", login: login, password: password, ip: ""},
		{name: "garbage ip", login: login, password: password, ip: garbage},
		{name: "ipv6", login: login, password: password, ip: "2001:db8::1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _, lim := newTestApp(t)

			ok, err := a.Check(tt.login, tt.password, tt.ip)
			require.ErrorIs(t, err, ErrInvalidRequest)
			require.False(t, ok)
			require.Empty(t, lim.allowCalls, "invalid request must not reach limiter")
		})
	}
}

func TestCheckWhitelistAllowsWithoutLimiter(t *testing.T) {
	a, _, lim := newTestApp(t)
	lim.allow = false
	require.NoError(t, a.AddToList(context.Background(), storage.White, subnet))

	ok, err := a.Check(login, password, "10.1.2.3") // адрес из подсети, а не сама подсеть
	require.NoError(t, err)
	require.True(t, ok)
	require.Empty(t, lim.allowCalls, "whitelisted ip must not spend limits")
}

func TestCheckBlacklistDeniesWithoutLimiter(t *testing.T) {
	a, _, lim := newTestApp(t)
	require.NoError(t, a.AddToList(context.Background(), storage.Black, subnet))

	ok, err := a.Check(login, password, clientIP)
	require.NoError(t, err)
	require.False(t, ok)
	require.Empty(t, lim.allowCalls)
}

func TestCheckWhitelistWinsOverBlacklist(t *testing.T) {
	a, _, lim := newTestApp(t)
	ctx := context.Background()
	require.NoError(t, a.AddToList(ctx, storage.Black, subnet))
	require.NoError(t, a.AddToList(ctx, storage.White, clientIP))

	ok, err := a.Check(login, password, clientIP)
	require.NoError(t, err)
	require.True(t, ok)
	require.Empty(t, lim.allowCalls)
}

func TestCheckPassesLimiterResult(t *testing.T) {
	for _, allow := range []bool{true, false} {
		t.Run(map[bool]string{true: "allowed", false: "denied"}[allow], func(t *testing.T) {
			a, _, lim := newTestApp(t)
			lim.allow = allow

			ok, err := a.Check(login, password, clientIP)
			require.NoError(t, err)
			require.Equal(t, allow, ok)
			require.Equal(t, []string{clientIP}, lim.allowCalls)
		})
	}
}

func TestCheckNormalizesIPForLimiter(t *testing.T) {
	a, _, lim := newTestApp(t)

	_, err := a.Check(login, password, "::ffff:10.0.0.1")
	require.NoError(t, err)
	require.Equal(t, []string{clientIP}, lim.allowCalls, "mapped ipv4 must share bucket with plain ipv4")
}

// --- Reset ---

func TestReset(t *testing.T) {
	tests := []struct {
		name          string
		login, ip     string
		wantLimiterIP string
	}{
		{name: "login only", login: login},
		{name: "ip only", ip: clientIP, wantLimiterIP: clientIP},
		{name: "both", login: login, ip: clientIP, wantLimiterIP: clientIP},
		{name: "ip is normalized", ip: "::ffff:10.0.0.1", wantLimiterIP: clientIP},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _, lim := newTestApp(t)

			require.NoError(t, a.Reset(tt.login, tt.ip))
			require.Equal(t, [][2]string{{tt.login, tt.wantLimiterIP}}, lim.resetCalls)
		})
	}
}

func TestResetInvalidRequest(t *testing.T) {
	tests := []struct {
		name      string
		login, ip string
	}{
		{name: "nothing to reset"},
		{name: "garbage ip", login: login, ip: garbage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _, lim := newTestApp(t)

			require.ErrorIs(t, a.Reset(tt.login, tt.ip), ErrInvalidRequest)
			require.Empty(t, lim.resetCalls)
		})
	}
}

func TestAddToList(t *testing.T) {
	a, st, _ := newTestApp(t)
	ctx := context.Background()

	require.NoError(t, a.AddToList(ctx, storage.Black, "10.1.2.3/8")) // нормализуется до 10.0.0.0/8
	require.Contains(t, st.data[storage.Black], netip.MustParsePrefix(subnet), "must be persisted")

	err := a.AddToList(ctx, storage.Black, subnet)
	require.ErrorIs(t, err, ErrAlreadyExists)
}

func TestAddToListInvalidRequest(t *testing.T) {
	tests := []struct {
		name   string
		list   storage.ListType
		subnet string
	}{
		{name: "garbage subnet", list: storage.White, subnet: garbage},
		{name: "ipv6 subnet", list: storage.White, subnet: "2001:db8::/32"},
		{name: "unknown list", list: storage.ListType("grey"), subnet: subnet},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, st, _ := newTestApp(t)

			require.ErrorIs(t, a.AddToList(context.Background(), tt.list, tt.subnet), ErrInvalidRequest)
			require.Empty(t, st.data[storage.White], "nothing must reach storage")
			require.Empty(t, st.data[storage.Black])
		})
	}
}

func TestAddToListStorageErrorKeepsMemoryUnchanged(t *testing.T) {
	a, st, lim := newTestApp(t)
	st.err = errDB

	err := a.AddToList(context.Background(), storage.White, subnet)
	require.ErrorIs(t, err, errDB)

	_, err = a.Check(login, password, clientIP)
	require.NoError(t, err)
	require.Equal(t, []string{clientIP}, lim.allowCalls)
}

func TestRemoveFromList(t *testing.T) {
	a, st, lim := newTestApp(t)
	ctx := context.Background()
	require.NoError(t, a.AddToList(ctx, storage.Black, subnet))

	require.NoError(t, a.RemoveFromList(ctx, storage.Black, subnet))
	require.Empty(t, st.data[storage.Black], "must be removed from storage")

	ok, err := a.Check(login, password, clientIP)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, []string{clientIP}, lim.allowCalls)

	require.ErrorIs(t, a.RemoveFromList(ctx, storage.Black, subnet), ErrNotFound)
}

func TestRemoveFromListStorageErrorKeepsMemoryUnchanged(t *testing.T) {
	a, st, _ := newTestApp(t)
	ctx := context.Background()
	require.NoError(t, a.AddToList(ctx, storage.Black, subnet))
	st.err = errDB

	require.ErrorIs(t, a.RemoveFromList(ctx, storage.Black, subnet), errDB)

	ok, err := a.Check(login, password, clientIP)
	require.NoError(t, err)
	require.False(t, ok, "subnet must still be blacklisted in memory")
}

func TestRemoveFromListInvalidRequest(t *testing.T) {
	a, _, _ := newTestApp(t)

	require.ErrorIs(t, a.RemoveFromList(context.Background(), storage.Black, garbage), ErrInvalidRequest)
}

func TestLoad(t *testing.T) {
	a, st, lim := newTestApp(t)
	st.data[storage.White][netip.MustParsePrefix("192.1.1.0/25")] = struct{}{}
	st.data[storage.Black][netip.MustParsePrefix(subnet)] = struct{}{}

	require.NoError(t, a.Load(context.Background()))

	ok, err := a.Check(login, password, "192.1.1.10")
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = a.Check(login, password, clientIP)
	require.NoError(t, err)
	require.False(t, ok)

	require.Empty(t, lim.allowCalls, "both ips are decided by lists")
}

func TestLoadStorageError(t *testing.T) {
	a, st, _ := newTestApp(t)
	st.err = errDB

	require.ErrorIs(t, a.Load(context.Background()), errDB)
}
