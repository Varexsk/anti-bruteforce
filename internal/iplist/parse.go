// Package iplist - white/black списки IPv4-подсетей в памяти и разбор подсетей и адресов из строк.
package iplist

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

var (
	ErrInvalidSubnet = errors.New("invalid subnet")
	ErrInvalidIP     = errors.New("invalid ip")
	ErrNotIPv4       = errors.New("only IPv4 is supported")
)

// ParsePrefix разбирает подсеть и нормализует её.
func ParsePrefix(s string) (netip.Prefix, error) {
	if !strings.Contains(s, "/") {
		addr, err := ParseIP(s)
		if err != nil {
			return netip.Prefix{}, fmt.Errorf("%w: %w", ErrInvalidSubnet, err)
		}
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}

	p, err := netip.ParsePrefix(s)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("%w: %q: %w", ErrInvalidSubnet, s, err)
	}

	if !p.Addr().Is4() {
		return netip.Prefix{}, fmt.Errorf("%w: %q: %w", ErrInvalidSubnet, s, ErrNotIPv4)
	}

	return p.Masked(), nil
}

// ParseIP разбирает IPv4-адрес.
func ParseIP(s string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%w: %q: %w", ErrInvalidIP, s, err)
	}

	addr = addr.Unmap()

	if !addr.Is4() {
		return netip.Addr{}, fmt.Errorf("%w: %q", ErrNotIPv4, s)
	}

	return addr, nil
}
