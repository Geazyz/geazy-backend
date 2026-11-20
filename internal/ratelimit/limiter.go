// Package ratelimit provides fixed-window rate limiting backed by Redis, with
// an in-process fallback when Redis is unavailable. Auth and LLM endpoints are
// the most important callers: failing open there would make brute-force and
// cost-abuse attacks trivial, so the fallback still enforces limits per replica.
package ratelimit

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type entry struct {
	count   int
	expires time.Time
}

type Limiter struct {
	rdb *redis.Client

	mu      sync.Mutex
	buckets map[string]entry
}

func New(rdb *redis.Client) *Limiter {
	return &Limiter{rdb: rdb, buckets: make(map[string]entry)}
}

// Allow returns true while the key is under limit for the current window.
// The returned duration is a hint for Retry-After.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration) {
	if limit <= 0 || window <= 0 {
		return true, 0
	}
	if l.rdb != nil {
		count, err := l.rdb.Incr(ctx, "rl:"+key).Result()
		if err == nil {
			if count == 1 {
				_ = l.rdb.Expire(ctx, "rl:"+key, window).Err()
			}
			if int(count) > limit {
				ttl, _ := l.rdb.TTL(ctx, "rl:"+key).Result()
				if ttl < 0 {
					ttl = window
				}
				return false, ttl
			}
			return true, 0
		}
	}
	return l.allowMemory(key, limit, window)
}

// Reset clears a key after a successful authentication so legitimate users
// are not locked out by earlier failed attempts once they prove ownership.
func (l *Limiter) Reset(ctx context.Context, key string) {
	if l.rdb != nil {
		_ = l.rdb.Del(ctx, "rl:"+key).Err()
	}
	l.mu.Lock()
	delete(l.buckets, key)
	l.mu.Unlock()
}

func (l *Limiter) allowMemory(key string, limit int, window time.Duration) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	// Opportunistic cleanup keeps the map bounded without a background goroutine.
	if len(l.buckets) > 10_000 {
		for k, v := range l.buckets {
			if now.After(v.expires) {
				delete(l.buckets, k)
			}
		}
	}

	b, ok := l.buckets[key]
	if !ok || now.After(b.expires) {
		l.buckets[key] = entry{count: 1, expires: now.Add(window)}
		return true, 0
	}
	if b.count >= limit {
		return false, time.Until(b.expires)
	}
	b.count++
	l.buckets[key] = b
	return true, 0
}
