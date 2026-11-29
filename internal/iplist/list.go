package iplist

import (
	"net/netip"
	"sync"
)

// List - список IPv4-подсетей.
type List struct {
	mu       sync.RWMutex
	prefixes map[netip.Prefix]struct{}
}

// New создаёт пустой список.
func New() *List {
	return &List{
		prefixes: make(map[netip.Prefix]struct{}),
	}
}

// Add добавляет подсеть. Возвращает true, если её ещё не было в списке.
func (l *List) Add(p netip.Prefix) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	p = p.Masked()

	_, exist := l.prefixes[p]

	l.prefixes[p] = struct{}{}

	return !exist
}

// Remove удаляет подсеть по точному совпадению. Возвращает true, если она была в списке.
func (l *List) Remove(p netip.Prefix) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	p = p.Masked()

	_, exist := l.prefixes[p]

	delete(l.prefixes, p)

	return exist
}

// Contains сообщает, входит ли ip хотя бы в одну подсеть списка.
func (l *List) Contains(ip netip.Addr) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()

	for p := range l.prefixes {
		if p.Contains(ip) {
			return true
		}
	}

	return false
}

// Load заменяет содержимое списка целиком.
func (l *List) Load(prefixes []netip.Prefix) {
	m := make(map[netip.Prefix]struct{}, len(prefixes))
	for _, p := range prefixes {
		m[p.Masked()] = struct{}{}
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.prefixes = m
}
