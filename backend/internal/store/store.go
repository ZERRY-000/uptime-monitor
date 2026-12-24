// Package store opens the Postgres and Redis connections every binary needs.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"uptime-monitor/config"
)

type Store struct {
	DB    *pgxpool.Pool
	Redis *redis.Client
}

// Open connects to both and pings them, so a wrong URL fails at startup.
func Open(ctx context.Context, cfg *config.Config) (*Store, error) {
	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("create db pool: %w", err)
	}
	s := &Store{DB: pool, Redis: redis.NewClient(opts)}
	if err := s.Ping(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Ping(ctx context.Context) error {
	if err := s.DB.Ping(ctx); err != nil {
		return fmt.Errorf("ping postgres: %w", err)
	}
	if err := s.Redis.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}
	return nil
}

func (s *Store) Close() {
	s.DB.Close()
	_ = s.Redis.Close()
}
