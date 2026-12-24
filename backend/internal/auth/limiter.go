package auth

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// The limit covers the whole API, not each IP: there is only one account to guess, and
// behind Docker or a proxy every client can look like the same IP. The cost is that someone
// guessing can also keep the owner from logging in; a session that is already open still works.
const (
	attemptsKey    = "login:attempts"
	attemptsLimit  = 10
	attemptsWindow = 15 * time.Minute
)

// RedisLimiter keeps the count in Redis, so it survives an API restart and is shared
// when several copies of the API run.
type RedisLimiter struct{ rdb *redis.Client }

func NewRedisLimiter(rdb *redis.Client) *RedisLimiter { return &RedisLimiter{rdb} }

func (l *RedisLimiter) Attempt(ctx context.Context) (time.Duration, error) {
	var count *redis.IntCmd
	var ttl *redis.DurationCmd
	// TxPipelined sends the three commands as one unit (MULTI/EXEC). If the API died between a
	// separate INCR and EXPIRE, the key would never expire and login would stay blocked.
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		count = p.Incr(ctx, attemptsKey)
		// NX: only the first attempt starts the clock, later ones don't extend it
		p.ExpireNX(ctx, attemptsKey, attemptsWindow)
		ttl = p.PTTL(ctx, attemptsKey)
		return nil
	})
	if err != nil {
		return 0, err
	}
	if count.Val() <= attemptsLimit {
		return 0, nil
	}
	return max(ttl.Val(), time.Second), nil
}

func (l *RedisLimiter) Reset(ctx context.Context) error {
	return l.rdb.Del(ctx, attemptsKey).Err()
}
