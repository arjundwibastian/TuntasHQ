package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	conf, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL configuration")
	}
	conf.MaxConns = 12
	conf.ConnConfig.ConnectTimeout = 4 * time.Second
	conf.ConnConfig.RuntimeParams["statement_timeout"] = "8000"
	conf.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "12000"
	pool, err := pgxpool.NewWithConfig(ctx, conf)
	if err != nil {
		return nil, errors.New("cannot open PostgreSQL pool")
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errors.New("cannot connect to PostgreSQL at DATABASE_URL")
	}
	return pool, nil
}
