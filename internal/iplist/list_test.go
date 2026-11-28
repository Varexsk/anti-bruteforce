package iplist

import (
	"net/netip"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	subnet25 = "192.1.1.0/25"
	host32   = "10.0.0.1/32"
	hostIP   = "10.0.0.1"
	anyNet   = "0.0.0.0/0"
)

var (
	prefix = netip.MustParsePrefix
	addr   = netip.MustParseAddr
)

func TestListEmpty(t *testing.T) {
	l := New()

	require.False(t, l.Contains(addr(hostIP)))
}

func TestListContains(t *testing.T) {
	tests := []struct {
		name   string
		subnet string
		ip     string
		want   bool
	}{
		{name: "first address of subnet", subnet: subnet25, ip: "192.1.1.0", want: true},
		{name: "last address of subnet", subnet: subnet25, ip: "192.1.1.127", want: true},
		{name: "first address after subnet", subnet: subnet25, ip: "192.1.1.128", want: false},
		{name: "address before subnet", subnet: subnet25, ip: "192.1.0.255", want: false},
		{name: "/32 contains itself", subnet: host32, ip: hostIP, want: true},
		{name: "/32 does not contain neighbour", subnet: host32, ip: "10.0.0.2", want: false},
		{name: "/0 contains everything", subnet: anyNet, ip: "203.0.113.7", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := New()
			l.Add(prefix(tt.subnet))

			require.Equal(t, tt.want, l.Contains(addr(tt.ip)))
		})
	}
}

func TestListAddDuplicate(t *testing.T) {
	l := New()

	require.True(t, l.Add(prefix(subnet25)))
	require.False(t, l.Add(prefix(subnet25)), "same subnet twice")
	require.False(t, l.Add(prefix("192.1.1.5/25")), "same subnet with host bits")
}

func TestListRemove(t *testing.T) {
	l := New()
	l.Add(prefix("192.1.1.0/24"))

	require.True(t, l.Remove(prefix("192.1.1.0/24")))
	require.False(t, l.Contains(addr("192.1.1.10")))

	require.False(t, l.Remove(prefix("192.1.1.0/24")), "already removed")
}

func TestListRemoveNormalizes(t *testing.T) {
	l := New()
	l.Add(prefix(subnet25))

	require.True(t, l.Remove(prefix("192.1.1.5/25")))
	require.False(t, l.Contains(addr("192.1.1.10")))
}

func TestListRemoveIsExact(t *testing.T) {
	l := New()
	l.Add(prefix("192.1.1.0/24"))

	require.False(t, l.Remove(prefix(subnet25)))
	require.True(t, l.Contains(addr("192.1.1.10")))
}

func TestListNestedSubnets(t *testing.T) {
	l := New()
	l.Add(prefix("10.0.0.0/8"))
	l.Add(prefix("10.1.0.0/16"))

	require.True(t, l.Remove(prefix("10.1.0.0/16")))
	require.True(t, l.Contains(addr("10.1.2.3")))

	require.True(t, l.Remove(prefix("10.0.0.0/8")))
	require.False(t, l.Contains(addr("10.1.2.3")))
}

func TestListLoad(t *testing.T) {
	l := New()
	l.Add(prefix("10.0.0.0/8"))

	l.Load([]netip.Prefix{prefix("192.1.1.5/25"), prefix("172.16.0.0/12")})

	require.False(t, l.Contains(addr(hostIP)), "old content must be replaced")
	require.True(t, l.Contains(addr("192.1.1.10")))
	require.True(t, l.Contains(addr("172.16.5.5")))
	require.False(t, l.Add(prefix(subnet25)))
}

func TestListConcurrent(t *testing.T) {
	l := New()
	ip := addr(hostIP)

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			l.Contains(ip)
		}()
		go func() {
			defer wg.Done()
			p := netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 0, 0, byte(i)}), 32)
			l.Add(p)
			l.Remove(p)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		l.Load([]netip.Prefix{prefix("10.0.0.0/8")})
	}()
	wg.Wait()

	require.True(t, l.Contains(ip))
}
