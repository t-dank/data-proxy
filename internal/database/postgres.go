// Package database opens read-only PostgreSQL connections.
package database

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(ctx context.Context, url string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.ConnConfig.RuntimeParams["application_name"] = "data-proxy"
	return pgxpool.NewWithConfig(ctx, cfg)
}

// IsQueryError tells a rejected query (bad SQL, permission) from an unreachable database.
func IsQueryError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr)
}

// Check prepares sql without running it, to catch schema mistakes at startup.
func Check(ctx context.Context, pool *pgxpool.Pool, sql string) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	_, err = conn.Conn().PgConn().Prepare(ctx, "", sql, nil)
	return err
}

// Target describes a connection string without its password.
func Target(url string) string {
	c, err := pgconn.ParseConfig(url)
	if err != nil || url == "" {
		return "-"
	}
	t := c.Host + ":" + strconv.Itoa(int(c.Port)) + "/" + c.Database
	if c.User != "" {
		t = c.User + "@" + t
	}
	return t
}
