package queue

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Job asks for one check of one monitor. MonitorID plus ScheduledAt name the round, so a job
// that is queued twice is recognised by the worker.
type Job struct {
	MonitorID   string
	ScheduledAt time.Time
}

// Publish adds the jobs to the stream in one round trip. After an error some of them may be
// queued already; publishing the same jobs again is safe.
func Publish(ctx context.Context, rdb *redis.Client, jobs []Job) error {
	_, err := rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		for _, j := range jobs {
			p.XAdd(ctx, &redis.XAddArgs{Stream: Stream, Values: []string{
				"monitor_id", j.MonitorID,
				"scheduled_at", j.ScheduledAt.UTC().Format(time.RFC3339Nano),
			}})
		}
		return nil
	})
	return err
}
