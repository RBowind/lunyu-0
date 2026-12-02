// Package memory 提供进程内端口实现，首版替代尚未接入的 Redis。
package memory

import (
	"context"
	"sync"
	"time"

	app "lunyu/internal/app/catalog"
	"lunyu/internal/platform/clock"
)

type entry struct {
	directory app.Directory
	expiresAt time.Time
}

// CatalogCache 是按 TTL 失效的进程内目录缓存，并发安全。
type CatalogCache struct {
	mu      sync.RWMutex
	ttl     time.Duration
	clock   clock.Clock
	entries map[string]entry
}

// NewCatalogCache 创建缓存；ttl 必须为正。
func NewCatalogCache(ttl time.Duration, c clock.Clock) (*CatalogCache, error) {
	if ttl <= 0 {
		return nil, errInvalidTTL
	}
	if c == nil {
		return nil, errMissingClock
	}
	return &CatalogCache{ttl: ttl, clock: c, entries: map[string]entry{}}, nil
}

// Load 返回未过期的目录。
func (c *CatalogCache) Load(context.Context) (app.Directory, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	item, ok := c.entries[cacheKey]
	if !ok || !c.clock.Now().Before(item.expiresAt) {
		return app.Directory{}, false
	}
	return item.directory, true
}

// Store 写入目录并刷新过期时间。
func (c *CatalogCache) Store(_ context.Context, directory app.Directory) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[cacheKey] = entry{directory: directory, expiresAt: c.clock.Now().Add(c.ttl)}
}

const cacheKey = "catalog"

var (
	errInvalidTTL   = errorString("catalog cache ttl must be positive")
	errMissingClock = errorString("catalog cache clock is required")
)

type errorString string

func (e errorString) Error() string { return string(e) }
