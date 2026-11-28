package persist

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// ErrNoURL marks a missing connection URL.
var ErrNoURL = errors.New("persist: connection URL not set")

// Environment variables of README §2.
const (
	EnvDatabaseURL     = "SHJ_DATABASE_URL"
	EnvRedisURL        = "SHJ_REDIS_URL"
	EnvTestDatabaseURL = "SHJ_TEST_DATABASE_URL"
	EnvTestRedisURL    = "SHJ_TEST_REDIS_URL"
	EnvRequireStores   = "SHJ_TEST_REQUIRE_STORES"
)

// Env is the service connection settings.
type Env struct {
	DatabaseURL string
	RedisURL    string
}

// EnvFrom reads the service settings through getenv (os.Getenv in
// production, a map in tests).
func EnvFrom(getenv func(string) string) Env {
	return Env{DatabaseURL: getenv(EnvDatabaseURL), RedisURL: getenv(EnvRedisURL)}
}

// Redact returns a URL with any password replaced, for logs and errors.
func Redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<unparsable URL>"
	}
	if u.User != nil {
		if _, has := u.User.Password(); has {
			u.User = url.UserPassword(u.User.Username(), "xxxxx")
		}
	}
	return u.String()
}

// redactErr strips the password of rawURL from an error message, in case a
// driver echoes the connection string.
func redactErr(err error, rawURL string) error {
	msg := err.Error()
	if u, perr := url.Parse(rawURL); perr == nil && u.User != nil {
		if pw, has := u.User.Password(); has && pw != "" {
			msg = strings.ReplaceAll(msg, pw, "xxxxx")
		}
	}
	return errors.New(msg)
}

// OpenPostgres opens a connection pool and pings it. searchPath, when not
// empty, is set on every connection (the integration fixture's schema).
func OpenPostgres(ctx context.Context, rawURL, searchPath string) (*pgxpool.Pool, error) {
	if rawURL == "" {
		return nil, fmt.Errorf("persist: postgres: %w", ErrNoURL)
	}
	cfg, err := pgxpool.ParseConfig(rawURL)
	if err != nil {
		return nil, fmt.Errorf("persist: postgres %s: bad URL: %w", Redact(rawURL), redactErr(err, rawURL))
	}
	if searchPath != "" {
		cfg.ConnConfig.RuntimeParams["search_path"] = searchPath
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("persist: postgres %s: %w", Redact(rawURL), redactErr(err, rawURL))
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("persist: postgres %s: unreachable: %w", Redact(rawURL), redactErr(err, rawURL))
	}
	return pool, nil
}

// OpenRedis opens a Redis client and pings it.
func OpenRedis(ctx context.Context, rawURL string) (*redis.Client, error) {
	if rawURL == "" {
		return nil, fmt.Errorf("persist: redis: %w", ErrNoURL)
	}
	opt, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("persist: redis %s: bad URL: %w", Redact(rawURL), redactErr(err, rawURL))
	}
	c := redis.NewClient(opt)
	if err := c.Ping(ctx).Err(); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("persist: redis %s: unreachable: %w", Redact(rawURL), redactErr(err, rawURL))
	}
	return c, nil
}
