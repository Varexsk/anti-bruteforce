// Package app — бизнес-логика сервиса
package app

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"

	"github.com/varexsk/anti-bruteforce/internal/iplist"
	"github.com/varexsk/anti-bruteforce/internal/storage"
)

var (
	ErrInvalidRequest = errors.New("invalid request")
	ErrAlreadyExists  = errors.New("subnet already exists")
	ErrNotFound       = errors.New("subnet not found")
)

// Storage — хранилище списков.
type Storage interface {
	Add(ctx context.Context, list storage.ListType, p netip.Prefix) (bool, error)
	Remove(ctx context.Context, list storage.ListType, p netip.Prefix) (bool, error)
	List(ctx context.Context, list storage.ListType) ([]netip.Prefix, error)
}

// Limiter — ограничитель частоты попыток.
type Limiter interface {
	Allow(login, password, ip string) bool
	Reset(login, ip string)
}

type App struct {
	storage Storage
	limiter Limiter
	white   *iplist.List
	black   *iplist.List

	mu sync.Mutex
}

// New создаёт приложение.
func New(storage Storage, limiter Limiter) *App {
	return &App{
		storage: storage,
		limiter: limiter,
		white:   iplist.New(),
		black:   iplist.New(),
	}
}

// Check проверяет попытку авторизации.
func (a *App) Check(login, password, ip string) (bool, error) {
	if login == "" || password == "" {
		return false, fmt.Errorf("%w: login and password are required", ErrInvalidRequest)
	}

	addr, err := iplist.ParseIP(ip)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}

	if a.white.Contains(addr) {
		return true, nil
	}

	if a.black.Contains(addr) {
		return false, nil
	}

	return a.limiter.Allow(login, password, addr.String()), nil
}

// Reset сбрасывает бакеты логина/ip.
func (a *App) Reset(login, ip string) error {
	if login == "" && ip == "" {
		return fmt.Errorf("%w: login or ip is required", ErrInvalidRequest)
	}

	var normalizedIP string

	if ip != "" {
		addr, err := iplist.ParseIP(ip)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidRequest, err)
		}
		normalizedIP = addr.String()
	}

	a.limiter.Reset(login, normalizedIP)

	return nil
}

// AddToList добавляет подсеть в список.
func (a *App) AddToList(ctx context.Context, list storage.ListType, subnet string) error {
	l, p, err := a.parseListRequest(list, subnet)
	if err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	added, err := a.storage.Add(ctx, list, p)
	if err != nil {
		return fmt.Errorf("add %s to %s list: %w", p, list, err)
	}
	if !added {
		return fmt.Errorf("%w: %s in %s list", ErrAlreadyExists, p, list)
	}

	l.Add(p)
	return nil
}

// RemoveFromList удаляет подсеть из списка.
func (a *App) RemoveFromList(ctx context.Context, list storage.ListType, subnet string) error {
	l, p, err := a.parseListRequest(list, subnet)
	if err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	removed, err := a.storage.Remove(ctx, list, p)
	if err != nil {
		return fmt.Errorf("remove %s from %s list: %w", p, list, err)
	}
	if !removed {
		return fmt.Errorf("%w: %s in %s list", ErrNotFound, p, list)
	}

	l.Remove(p)
	return nil
}

// Load загружает оба списка из хранилища в память.
func (a *App) Load(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	for _, list := range []storage.ListType{storage.White, storage.Black} {
		prefixes, err := a.storage.List(ctx, list)
		if err != nil {
			return fmt.Errorf("load %s list: %w", list, err)
		}

		l, err := a.listFor(list)
		if err != nil {
			return err
		}
		l.Load(prefixes)
	}
	return nil
}

// parseListRequest проверяет тип списка и разбирает подсеть.
func (a *App) parseListRequest(list storage.ListType, subnet string) (*iplist.List, netip.Prefix, error) {
	l, err := a.listFor(list)
	if err != nil {
		return nil, netip.Prefix{}, err
	}

	p, err := iplist.ParsePrefix(subnet)
	if err != nil {
		return nil, netip.Prefix{}, fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}
	return l, p, nil
}

func (a *App) listFor(list storage.ListType) (*iplist.List, error) {
	switch list {
	case storage.White:
		return a.white, nil
	case storage.Black:
		return a.black, nil
	default:
		return nil, fmt.Errorf("%w: unknown list %q", ErrInvalidRequest, list)
	}
}
