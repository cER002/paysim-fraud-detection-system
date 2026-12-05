package database

import (
	"context"
	"fmt"
	"net"
	"net/url"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config contains the info needed to connect to PostgreSQL
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
}

// Open creates a PostgreSQL connection pool and checks if it can connect
func Open(ctx context.Context, config Config) (*pgxpool.Pool, error) {
	if config.Host == "" || config.Port == "" || config.User == "" || config.Database == "" {
		return nil, fmt.Errorf("database host, port, user, and database are required")
	}

	connectionURL := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(config.User, config.Password),
		Host:   net.JoinHostPort(config.Host, config.Port),
		Path:   "/" + config.Database,
	}

	pool, err := pgxpool.New(ctx, connectionURL.String())
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}

	return pool, nil
}
