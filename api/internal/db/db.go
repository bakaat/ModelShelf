// Package db owns the Postgres pool and schema migrations.
package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RetryPolicy is the exponential backoff used while Postgres is unreachable.
type RetryPolicy struct{ Initial, Max time.Duration }

// Open connects and pings, retrying with backoff until it succeeds or ctx is done.
// On ctx end it returns the context error.
func Open(ctx context.Context, dsn string, retry RetryPolicy, log *slog.Logger) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// Never return raw *url.Error strings that could embed DB_PASSWORD.
		var ue *url.Error
		if errors.As(err, &ue) && ue.Err != nil {
			return nil, fmt.Errorf("parse database url: %w", ue.Err)
		}
		return nil, errors.New("parse database url: invalid connection string")
	}
	return openConfig(ctx, cfg, retry, log)
}

func openConfig(ctx context.Context, cfg *pgxpool.Config, retry RetryPolicy, log *slog.Logger) (*pgxpool.Pool, error) {
	delay := retry.Initial
	for attempt := 1; ; attempt++ {
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				return pool, nil
			}
			pool.Close()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Warn("database not reachable, retrying", "attempt", attempt, "retry_in", delay, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, retry.Max)
	}
}
