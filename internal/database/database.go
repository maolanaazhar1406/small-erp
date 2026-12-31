package database

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/tenant"
)

func NewPool(databaseURL, searchPath string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("unable to parse database URL: %w", err)
	}

	if searchPath != "" {
		config.ConnConfig.RuntimeParams["search_path"] = searchPath
	}

	config.MaxConns = 20
	config.MinConns = 2
	config.MaxConnLifetime = 30 * time.Minute
	config.MaxConnIdleTime = 5 * time.Minute

	// Apply company context to every acquired connection. Row Level Security
	// policies read app.current_company_id, so this keeps existing repository
	// queries company-scoped without rewriting every SQL statement.
	// Ganti role koneksi ke role aplikasi non-superuser agar RLS benar-benar
	// ditegakkan (owner/superuser PostgreSQL selalu melewati RLS).
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, `SET ROLE erp_app`); err != nil {
			return fmt.Errorf("failed to SET ROLE erp_app (run migrations first): %w", err)
		}
		_, err := conn.Exec(ctx, `SELECT set_config('app.current_company_id', $1, false)`, "1")
		return err
	}
	config.BeforeAcquire = func(ctx context.Context, conn *pgx.Conn) bool {
		companyID := tenant.CompanyID(ctx)
		if _, err := conn.Exec(ctx, `SELECT set_config('app.current_company_id', $1, false)`, strconv.Itoa(companyID)); err != nil {
			slog.Error("failed to set company context on connection", "error", err)
			return false
		}
		return true
	}

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return nil, fmt.Errorf("unable to create connection pool: %w", err)
	}

	return pool, nil
}

func WaitForDB(pool *pgxpool.Pool, maxRetries int) error {
	for i := 0; i < maxRetries; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := pool.Ping(ctx)
		cancel()
		if err == nil {
			slog.Info("database connection established")
			return nil
		}
		slog.Warn("waiting for database", "attempt", i+1, "error", err)
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("could not connect to database after %d attempts", maxRetries)
}
