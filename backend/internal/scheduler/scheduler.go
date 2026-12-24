// Package scheduler queues a check for every monitor that is due and deletes old results.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"uptime-monitor/internal/queue"
)

const (
	tickEvery    = time.Second
	batchSize    = 100
	batchTimeout = 5 * time.Second // a hung Postgres or Redis must not hold the row locks for long

	cleanupEvery     = time.Hour
	cleanupBatchSize = 5000
	cleanupTimeout   = 30 * time.Second
)

type Scheduler struct {
	db  *pgxpool.Pool
	rdb *redis.Client
}

func New(db *pgxpool.Pool, rdb *redis.Client) *Scheduler {
	return &Scheduler{db: db, rdb: rdb}
}

// Run works until ctx is cancelled. Errors are logged and tried again on the next round, so
// Postgres or Redis may go away for a while.
func (s *Scheduler) Run(ctx context.Context) {
	var wg sync.WaitGroup
	// two loops: a long cleanup must not delay the checks
	wg.Go(func() { every(ctx, "queue due monitors", tickEvery, s.queueDue) })
	wg.Go(func() { every(ctx, "delete old checks", cleanupEvery, s.deleteOldChecks) })
	wg.Wait()
}

// every runs job now and then once per interval, until ctx is cancelled.
func every(ctx context.Context, name string, interval time.Duration, job func(context.Context) error) {
	// if a round takes longer than the interval, the ticker drops the missed ticks
	t := time.NewTicker(interval)
	defer t.Stop()
	failing := false
	for {
		err := job(ctx)
		if ctx.Err() != nil {
			return // stopping: an error here only means the round was cut off
		}
		// log only the change, or an outage would write a line every second
		if err != nil && !failing {
			slog.Error("failed, will keep trying", "job", name, "error", err)
		} else if err == nil && failing {
			slog.Info("works again", "job", name)
		}
		failing = err != nil

		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// queueDue queues every due monitor, one batch per transaction.
func (s *Scheduler) queueDue(ctx context.Context) error {
	for {
		n, err := s.queueBatch(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			slog.Info("queued checks", "count", n)
		}
		if n < batchSize {
			return nil
		}
	}
}

// queueBatch claims up to batchSize due monitors, queues one job for each and moves them to
// their next round. It returns how many it queued.
func (s *Scheduler) queueBatch(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, batchTimeout)
	defer cancel()

	var jobs []queue.Job
	// BeginFunc commits if the function returns nil and rolls back otherwise
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// FOR UPDATE locks the rows until the transaction ends. SKIP LOCKED makes a second
		// scheduler pass over them instead of waiting. If the first one commits just before the
		// second gets to a row, Postgres checks the WHERE again on the new version of the row:
		// it is no longer due, so it is not queued twice.
		rows, err := tx.Query(ctx, `
			SELECT id::text, next_check_at FROM monitors
			WHERE next_check_at <= now() AND is_delete = FALSE AND is_paused = FALSE
			ORDER BY next_check_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED`, batchSize)
		if err != nil {
			return fmt.Errorf("claim due monitors: %w", err)
		}
		jobs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[queue.Job])
		if err != nil {
			return fmt.Errorf("claim due monitors: %w", err)
		}
		if len(jobs) == 0 {
			return nil
		}

		// Redis before the commit. A crash in between rolls next_check_at back, so the same job
		// is queued again and the worker drops the repeat. The other way round, the crash would
		// lose the job.
		if err := queue.Publish(ctx, s.rdb, jobs); err != nil {
			return fmt.Errorf("queue jobs: %w", err)
		}

		ids := make([]string, len(jobs))
		for i, j := range jobs {
			ids[i] = j.MonitorID
		}
		// Add as many whole intervals as it takes to pass now(): usually one, more after
		// downtime, so the missed rounds are skipped instead of queued all at once.
		// Example, every 60 s and 150 s late: floor(150/60) + 1 = 3 intervals, due in 30 s.
		_, err = tx.Exec(ctx, `
			UPDATE monitors
			SET next_check_at = next_check_at + interval '1 second' * interval_seconds *
				(floor(extract(epoch FROM now() - next_check_at) / interval_seconds) + 1)
			WHERE id = ANY($1::text[]::uuid[]) AND is_delete = FALSE`, ids)
		if err != nil {
			return fmt.Errorf("move next_check_at: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(jobs), nil
}

// deleteOldChecks deletes results older than 30 days. Small batches keep each transaction short.
func (s *Scheduler) deleteOldChecks(ctx context.Context) error {
	var total int64
	for {
		n, err := s.deleteBatch(ctx)
		if err != nil {
			return err
		}
		total += n
		if n < cleanupBatchSize {
			break
		}
	}
	if total > 0 {
		slog.Info("deleted old checks", "count", total)
	}
	return nil
}

func (s *Scheduler) deleteBatch(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, cleanupTimeout)
	defer cancel()
	// DELETE has no LIMIT, so pick the ids first
	tag, err := s.db.Exec(ctx, `
		DELETE FROM checks WHERE id = ANY(ARRAY(
			SELECT id FROM checks
			WHERE scheduled_at < now() - interval '30 days'
			ORDER BY scheduled_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED))`, cleanupBatchSize)
	if err != nil {
		return 0, fmt.Errorf("delete old checks: %w", err)
	}
	return tag.RowsAffected(), nil
}
