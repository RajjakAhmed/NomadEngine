package store

import (
	"context"
	"embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid database configuration")
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database unavailable: %w", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		pool.Close()
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(7425929)"); err == nil {
		_, err = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY)")
	}
	if err == nil {
		entries, readErr := migrations.ReadDir("migrations")
		err = readErr
		for _, entry := range entries {
			if err != nil {
				break
			}
			var applied bool
			err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name=$1)", entry.Name()).Scan(&applied)
			if err != nil || applied {
				continue
			}
			var sql []byte
			sql, err = migrations.ReadFile("migrations/" + entry.Name())
			if err == nil {
				_, err = tx.Exec(ctx, string(sql))
			}
			if err == nil {
				_, err = tx.Exec(ctx, "INSERT INTO schema_migrations(name) VALUES($1)", entry.Name())
			}
		}
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		_ = tx.Rollback(ctx)
		defer pool.Close()
		return nil, fmt.Errorf("migration failed: %w", err)
	}
	return pool, nil
}
