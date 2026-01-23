package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	sqlc "shieldly/internal/store/sqlc"
)

type Store struct {
	Pool    *pgxpool.Pool
	Queries *sqlc.Queries
	Config  StoreConfig
}

type StoreConfig struct {
	APIKeyRotationGrace time.Duration
}

func New(ctx context.Context, databaseURL string, config StoreConfig) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return &Store{
		Pool:    pool,
		Queries: sqlc.New(pool),
		Config:  config,
	}, nil
}

func (s *Store) Close() {
	if s == nil || s.Pool == nil {
		return
	}
	s.Pool.Close()
}
