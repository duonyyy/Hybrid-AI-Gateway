// Package cache provides a bounded Valkey/Redis client for ephemeral non-financial state.
package cache

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrUnavailable = errors.New("cache unavailable")
	ErrMiss        = errors.New("cache miss")
	ErrInvalid     = errors.New("invalid cache argument")
)

const (
	defaultTimeout  = 2 * time.Second
	defaultPoolSize = 16
)

// Options configures bounded Valkey/Redis timeouts and connection pooling.
type Options struct {
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	PoolSize     int
}

// Client wraps a bounded go-redis client with sanitized error boundaries.
type Client struct {
	rdb     *redis.Client
	timeout time.Duration
}

// Open parses rawURL, configures bounded timeouts and pooling, and verifies startup connectivity.
func Open(ctx context.Context, rawURL string, opts ...Options) (*Client, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "redis" && u.Scheme != "rediss") || u.Hostname() == "" {
		return nil, ErrInvalid
	}
	parsed, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, ErrInvalid
	}

	cfg := Options{
		DialTimeout:  defaultTimeout,
		ReadTimeout:  defaultTimeout,
		WriteTimeout: defaultTimeout,
		PoolSize:     defaultPoolSize,
	}
	if len(opts) > 0 {
		o := opts[0]
		if o.DialTimeout > 0 {
			cfg.DialTimeout = o.DialTimeout
		}
		if o.ReadTimeout > 0 {
			cfg.ReadTimeout = o.ReadTimeout
		}
		if o.WriteTimeout > 0 {
			cfg.WriteTimeout = o.WriteTimeout
		}
		if o.PoolSize > 0 {
			cfg.PoolSize = o.PoolSize
		}
	}

	parsed.DialTimeout = cfg.DialTimeout
	parsed.ReadTimeout = cfg.ReadTimeout
	parsed.WriteTimeout = cfg.WriteTimeout
	parsed.PoolSize = cfg.PoolSize
	// PoolSize is only the base size in go-redis, not a hard connection cap.
	// Override URL options so callers cannot disable cancellation or lift limits.
	parsed.MaxActiveConns = cfg.PoolSize
	parsed.MaxIdleConns = cfg.PoolSize
	parsed.PipelinePoolSize = -1
	parsed.PoolTimeout = cfg.DialTimeout
	parsed.ContextTimeoutEnabled = true
	parsed.MinIdleConns = 0
	// Zero selects the library default (three retries); -1 disables retries.
	parsed.MaxRetries = -1
	parsed.DisableIndentity = true

	rdb := redis.NewClient(parsed)
	c := &Client{rdb: rdb, timeout: cfg.DialTimeout}
	if err := c.Ping(ctx); err != nil {
		_ = rdb.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return ErrUnavailable
	}
	pingCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if err := c.rdb.Ping(pingCtx).Err(); err != nil {
		return ErrUnavailable
	}
	return nil
}

func (c *Client) Get(ctx context.Context, key string) ([]byte, error) {
	if strings.TrimSpace(key) == "" {
		return nil, ErrInvalid
	}
	if c == nil || c.rdb == nil {
		return nil, ErrUnavailable
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	val, err := c.rdb.Get(opCtx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrMiss
	}
	if err != nil {
		return nil, ErrUnavailable
	}
	return val, nil
}

func (c *Client) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if strings.TrimSpace(key) == "" || ttl <= 0 {
		return ErrInvalid
	}
	if c == nil || c.rdb == nil {
		return ErrUnavailable
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if err := c.rdb.Set(opCtx, key, value, ttl).Err(); err != nil {
		return ErrUnavailable
	}
	return nil
}

func (c *Client) Delete(ctx context.Context, key string) error {
	if strings.TrimSpace(key) == "" {
		return ErrInvalid
	}
	if c == nil || c.rdb == nil {
		return ErrUnavailable
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if err := c.rdb.Del(opCtx, key).Err(); err != nil {
		return ErrUnavailable
	}
	return nil
}

func (c *Client) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}
