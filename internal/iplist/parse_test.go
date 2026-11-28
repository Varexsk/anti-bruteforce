package iplist

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParsePrefix(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr []error
	}{
		{name: "network address", in: subnet25, want: subnet25},
		{name: "host bits are masked", in: "192.1.1.5/25", want: subnet25},
		{name: "single host", in: host32, want: host32},
		{name: "whole internet", in: anyNet, want: anyNet},
		{name: "bare ip becomes /32", in: hostIP, want: host32},
		{name: "bare mapped ip becomes ipv4 /32", in: "::ffff:10.0.0.1", want: host32},

		{name: "empty", in: "", wantErr: []error{ErrInvalidSubnet, ErrInvalidIP}},
		{name: "garbage", in: "abc", wantErr: []error{ErrInvalidSubnet, ErrInvalidIP}},
		{name: "garbage with mask", in: "abc/24", wantErr: []error{ErrInvalidSubnet}},
		{name: "mask too long", in: "10.0.0.0/33", wantErr: []error{ErrInvalidSubnet}},
		{name: "octet out of range", in: "300.1.1.1/24", wantErr: []error{ErrInvalidSubnet}},
		{name: "ipv6 subnet", in: "2001:db8::/32", wantErr: []error{ErrInvalidSubnet, ErrNotIPv4}},
		{name: "bare ipv6", in: "2001:db8::1", wantErr: []error{ErrInvalidSubnet, ErrNotIPv4}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePrefix(tt.in)

			if len(tt.wantErr) > 0 {
				for _, want := range tt.wantErr {
					require.ErrorIs(t, err, want)
				}
				require.Equal(t, netip.Prefix{}, got, "on error prefix must be zero")
				return
			}

			require.NoError(t, err)
			require.Equal(t, netip.MustParsePrefix(tt.want), got)
		})
	}
}

func TestParseIP(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "ipv4", in: hostIP, want: hostIP},
		{name: "ipv4 mapped to ipv6 is unmapped", in: "::ffff:10.0.0.1", want: hostIP},

		{name: "empty", in: "", wantErr: ErrInvalidIP},
		{name: "garbage", in: "abc", wantErr: ErrInvalidIP},
		{name: "octet out of range", in: "10.0.0.256", wantErr: ErrInvalidIP},
		{name: "subnet is not an ip", in: "10.0.0.0/24", wantErr: ErrInvalidIP},
		{name: "ipv6", in: "2001:db8::1", wantErr: ErrNotIPv4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseIP(tt.in)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, netip.Addr{}, got, "on error addr must be zero")
				return
			}

			require.NoError(t, err)
			require.Equal(t, netip.MustParseAddr(tt.want), got)
		})
	}
}
