// Package postgres — хранилище white/black-списков в Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/varexsk/anti-bruteforce/internal/storage"
)

var ErrNotConnected = errors.New("storage is not connected")

type Storage struct {
	dsn  string
	pool *pgxpool.Pool
}

// New создаёт хранилище.
func New(dsn string) *Storage {
	return &Storage{dsn: dsn}
}

// Connect создаёт пул соединений.
func (s *Storage) Connect(ctx context.Context) error {
	pool, err := pgxpool.New(ctx, s.dsn)
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("ping db: %w", err)
	}

	s.pool = pool
	return nil
}

// Close закрывает пул соединений.
func (s *Storage) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

// Add добавляет подсеть в список.
func (s *Storage) Add(ctx context.Context, list storage.ListType, p netip.Prefix) (bool, error) {
	if s.pool == nil {
		return false, ErrNotConnected
	}

	const query = `INSERT INTO subnets (list, subnet) VALUES ($1, $2) ON CONFLICT DO NOTHING`

	tag, err := s.pool.Exec(ctx, query, list, p.Masked())
	if err != nil {
		return false, fmt.Errorf("insert subnet: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Remove удаляет подсеть из списка.
func (s *Storage) Remove(ctx context.Context, list storage.ListType, p netip.Prefix) (bool, error) {
	if s.pool == nil {
		return false, ErrNotConnected
	}

	const query = `DELETE FROM subnets WHERE list = $1 AND subnet = $2`

	tag, err := s.pool.Exec(ctx, query, list, p.Masked())
	if err != nil {
		return false, fmt.Errorf("delete subnet: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// List возвращает все подсети списка.
func (s *Storage) List(ctx context.Context, list storage.ListType) ([]netip.Prefix, error) {
	if s.pool == nil {
		return nil, ErrNotConnected
	}

	const query = `SELECT subnet FROM subnets WHERE list = $1`

	rows, err := s.pool.Query(ctx, query, list)
	if err != nil {
		return nil, fmt.Errorf("select subnets: %w", err)
	}

	prefixes, err := pgx.CollectRows(rows, pgx.RowTo[netip.Prefix])
	if err != nil {
		return nil, fmt.Errorf("scan subnets: %w", err)
	}
	return prefixes, nil
}
