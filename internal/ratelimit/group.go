package ratelimit

import "time"

// group - все бакеты одного вида (логины, пароли или IP) с общим правилом.
type group struct {
	rule    rule
	buckets map[string]*bucket
}

// get возвращает пополненный бакет по ключу, создавая новый (полный), если его нет.
func (g *group) get(key string, now time.Time) *bucket {
	b, ok := g.buckets[key]
	if !ok {
		b = newBucket(g.rule, now)
		g.buckets[key] = b
		return b
	}
	b.refill(now, g.rule)
	return b
}

// cleanup удаляет бакеты, восстановившиеся до полной ёмкости.
func (g *group) cleanup(now time.Time) {
	for key, b := range g.buckets {
		b.refill(now, g.rule)
		if b.tokens >= g.rule.capacity {
			delete(g.buckets, key)
		}
	}
}
