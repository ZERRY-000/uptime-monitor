package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	// How long a job may stay unacked before another worker takes it over. Longer than a worker
	// can hold one (30 s check + database), or two workers would check the same round.
	claimIdle  = 60 * time.Second
	claimEvery = 15 * time.Second
	// go-redis doesn't stop a blocked read when ctx is cancelled, so this also delays shutdown
	readBlock = 2 * time.Second
)

// Delivery is one job handed to this worker. It stays pending in Redis until Done.
type Delivery struct {
	ID          string // of the stream entry
	MonitorID   uuid.UUID
	ScheduledAt time.Time
}

// Consumer reads jobs as one member of the group. Next is for a single goroutine; Done is for any.
type Consumer struct {
	rdb       *redis.Client
	name      string
	claimIdle time.Duration
	nextClaim time.Time
}

// NewConsumer needs a name that no other running worker has.
func NewConsumer(rdb *redis.Client, name string) *Consumer {
	return &Consumer{rdb: rdb, name: name, claimIdle: claimIdle}
}

// Next returns one job, or nil if there is none right now. Jobs left behind by a dead worker
// come first.
func (c *Consumer) Next(ctx context.Context) (*Delivery, error) {
	msg, err := c.claim(ctx)
	if msg == nil && err == nil {
		msg, err = c.read(ctx)
	}
	if redis.HasErrorPrefix(err, "NOGROUP") {
		// Redis came back without its data
		return nil, EnsureGroup(ctx, c.rdb)
	}
	if msg == nil || err != nil {
		return nil, err
	}

	d, err := parse(msg)
	if err != nil {
		// it won't get better by retrying
		slog.Warn("dropped a malformed job", "id", msg.ID, "error", err)
		return nil, c.Done(ctx, msg.ID)
	}
	return d, nil
}

// read waits up to readBlock for a new job.
func (c *Consumer) read(ctx context.Context) (*redis.XMessage, error) {
	res, err := c.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    Group,
		Consumer: c.name,
		Streams:  []string{Stream, ">"}, // ">": entries that no worker has been given yet
		Count:    1,
		Block:    readBlock,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil // nothing came
	}
	if err != nil {
		return nil, fmt.Errorf("read job: %w", err)
	}
	return &res[0].Messages[0], nil
}

// claim takes over one job that has been pending for longer than claimIdle. Taking it resets
// its idle time, so two workers can't claim the same one.
func (c *Consumer) claim(ctx context.Context) (*redis.XMessage, error) {
	if time.Now().Before(c.nextClaim) {
		return nil, nil
	}
	// each call looks at a few pending jobs and says where to go on; "0-0" is both start and end
	for start := "0-0"; ; {
		msgs, next, err := c.rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
			Stream: Stream, Group: Group, Consumer: c.name, MinIdle: c.claimIdle, Start: start, Count: 1,
		}).Result()
		if err != nil {
			return nil, fmt.Errorf("claim job: %w", err)
		}
		if len(msgs) > 0 {
			slog.Info("took over a job", "id", msgs[0].ID)
			return &msgs[0], nil // nextClaim stays, so the next call looks for more at once
		}
		if next == "0-0" {
			c.nextClaim = time.Now().Add(claimEvery)
			return nil, nil
		}
		start = next
	}
}

// Done acks the job and deletes it, so the stream doesn't grow. MULTI makes it both or neither:
// an entry that is acked but not deleted would stay forever.
func (c *Consumer) Done(ctx context.Context, id string) error {
	_, err := c.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.XAck(ctx, Stream, Group, id)
		p.XDel(ctx, Stream, id)
		return nil
	})
	if err != nil {
		return fmt.Errorf("ack job: %w", err)
	}
	return nil
}

func parse(msg *redis.XMessage) (*Delivery, error) {
	monitorID, _ := msg.Values["monitor_id"].(string)
	scheduledAt, _ := msg.Values["scheduled_at"].(string)
	id, err := uuid.Parse(monitorID)
	if err != nil {
		return nil, fmt.Errorf("monitor_id: %w", err)
	}
	at, err := time.Parse(time.RFC3339Nano, scheduledAt)
	if err != nil {
		return nil, fmt.Errorf("scheduled_at: %w", err)
	}
	return &Delivery{ID: msg.ID, MonitorID: id, ScheduledAt: at}, nil
}
