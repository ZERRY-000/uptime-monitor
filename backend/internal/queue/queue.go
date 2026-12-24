// Package queue names the Redis stream that carries check jobs from the scheduler to the workers.
package queue

import (
	"context"
	"strings"

	"github.com/redis/go-redis/v9"
)

const (
	Stream = "checks"  // the scheduler XADDs one entry per due monitor
	Group  = "workers" // every worker reads in this group, so each entry goes to one of them
)

// EnsureGroup creates the stream and its consumer group. Safe to call on every start:
// an existing group is left as it is.
func EnsureGroup(ctx context.Context, rdb *redis.Client) error {
	// "0": a group created after the scheduler started still gets the jobs already waiting
	err := rdb.XGroupCreateMkStream(ctx, Stream, Group, "0").Err()
	if err != nil && strings.HasPrefix(err.Error(), "BUSYGROUP") {
		return nil
	}
	return err
}
