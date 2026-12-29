// Package cache 提供带过期时间的键值存储：优先 Redis，不可用时退回进程内存。
package cache

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
)

type Cache interface {
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	// Get 在 key 不存在或已过期时返回 ok=false
	Get(ctx context.Context, key string) (value string, ok bool, err error)
	// Incr 自增计数并返回新值，仅在首次创建时设置过期时间
	Incr(ctx context.Context, key string, ttl time.Duration) (int64, error)
	Del(ctx context.Context, keys ...string) error
}

type redisCache struct{ c *redis.Client }

func NewRedis(c *redis.Client) Cache { return redisCache{c} }

func (r redisCache) Set(ctx context.Context, k, v string, ttl time.Duration) error {
	return r.c.Set(ctx, k, v, ttl).Err()
}

func (r redisCache) Get(ctx context.Context, k string) (string, bool, error) {
	v, err := r.c.Get(ctx, k).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (r redisCache) Incr(ctx context.Context, k string, ttl time.Duration) (int64, error) {
	pipe := r.c.TxPipeline()
	pipe.SetNX(ctx, k, 0, ttl)
	n := pipe.Incr(ctx, k)
	_, err := pipe.Exec(ctx)
	return n.Val(), err
}

func (r redisCache) Del(ctx context.Context, keys ...string) error {
	return r.c.Del(ctx, keys...).Err()
}

type entry struct {
	value   string
	count   int64
	expires time.Time
}

type memoryCache struct {
	mu sync.Mutex
	m  map[string]entry
}

func NewMemory() Cache { return &memoryCache{m: map[string]entry{}} }

// purge 清掉过期项，调用方须持锁。数据量很小，直接全表扫描。
func (c *memoryCache) purge() {
	now := time.Now()
	for k, e := range c.m {
		if now.After(e.expires) {
			delete(c.m, k)
		}
	}
}

func (c *memoryCache) Set(_ context.Context, k, v string, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purge()
	c.m[k] = entry{value: v, expires: time.Now().Add(ttl)}
	return nil
}

func (c *memoryCache) Get(_ context.Context, k string) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purge()
	e, ok := c.m[k]
	return e.value, ok, nil
}

func (c *memoryCache) Incr(_ context.Context, k string, ttl time.Duration) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purge()
	e, ok := c.m[k]
	if !ok {
		e.expires = time.Now().Add(ttl)
	}
	e.count++
	c.m[k] = e
	return e.count, nil
}

func (c *memoryCache) Del(_ context.Context, keys ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range keys {
		delete(c.m, k)
	}
	return nil
}
