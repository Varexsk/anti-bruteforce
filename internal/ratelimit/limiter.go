package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

// Config - лимиты попыток авторизации за Interval.
type Config struct {
	Login    int
	Password int
	IP       int
	Interval time.Duration
}

// Limiter ограничивает частоту попыток по логину, паролю и IP.
type Limiter struct {
	mu        sync.Mutex
	now       func() time.Time
	logins    group
	passwords group
	ips       group
}

// New создаёт лимитер. Все значения >0.
func New(cfg Config) *Limiter {
	return &Limiter{
		logins: group{
			rule:    newRule(cfg.Login, cfg.Interval),
			buckets: make(map[string]*bucket),
		},
		passwords: group{
			rule:    newRule(cfg.Password, cfg.Interval),
			buckets: make(map[string]*bucket),
		},
		ips: group{
			rule:    newRule(cfg.IP, cfg.Interval),
			buckets: make(map[string]*bucket),
		},
		now: time.Now,
	}
}

// Allow проверяет попытку авторизации. Попытка списывается со всех трёх бакетов.
func (l *Limiter) Allow(login, password, ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()

	lb := l.logins.get(login, now)
	pb := l.passwords.get(hashPassword(password), now)
	ib := l.ips.get(ip, now)

	if !lb.available() || !pb.available() || !ib.available() {
		return false
	}

	lb.take()
	pb.take()
	ib.take()

	return true
}

// Reset сбрасывает бакеты переданных логина и IP. Если передаем пустую строку, то не трогаем
// Бакет пароля не сбрасывается — защита от обратного брутфорса.
func (l *Limiter) Reset(login, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if login != "" {
		delete(l.logins.buckets, login)
	}

	if ip != "" {
		delete(l.ips.buckets, ip)
	}
}

// Cleanup удаляет полностью восстановившиеся бакеты.
func (l *Limiter) Cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()

	l.ips.cleanup(now)
	l.logins.cleanup(now)
	l.passwords.cleanup(now)
}

// RunCleanup вызывает Cleanup каждые every, пока не отменён ctx.
func (l *Limiter) RunCleanup(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.Cleanup()
		}
	}
}

func hashPassword(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}
