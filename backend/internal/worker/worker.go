// Package worker takes check jobs from the queue, probes the sites and saves the results.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"uptime-monitor/internal/probe"
	"uptime-monitor/internal/queue"
)

const (
	maxChecks     = 10              // at the same time, per worker
	dbTimeout     = 5 * time.Second // for each step that uses Postgres
	retryPause    = 2 * time.Second // after an error, so an outage doesn't become a busy loop
	shutdownGrace = 7 * time.Second // Compose kills after 10 (stop_grace_period)
)

type Worker struct {
	db    *pgxpool.Pool
	jobs  *queue.Consumer
	probe *probe.Prober
}

func New(db *pgxpool.Pool, jobs *queue.Consumer, p *probe.Prober) *Worker {
	return &Worker{db: db, jobs: jobs, probe: p}
}

// Run works until ctx is cancelled, then finishes the checks in hand. Errors are logged and the
// job stays pending in Redis, so Postgres or Redis may go away for a while.
func (w *Worker) Run(ctx context.Context) {
	// ctx says "take no more jobs". The checks use work, which lives a little longer.
	work, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	context.AfterFunc(ctx, func() { time.AfterFunc(shutdownGrace, cancel) })

	var wg sync.WaitGroup
	defer wg.Wait()
	// A channel used as a counter: sending takes a slot and waits while all are taken. The slot
	// comes before the job, so a busy worker leaves the jobs for others.
	slots := make(chan struct{}, maxChecks)
	for {
		select {
		case <-ctx.Done():
			return
		case slots <- struct{}{}:
		}
		job, err := w.jobs.Next(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("no job from the queue, will retry", "error", err)
			sleep(ctx, retryPause)
		}
		if job == nil {
			<-slots
			continue
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if err := w.handle(work, job); err != nil {
				slog.Error("check not finished, will be retried", "monitor_id", job.MonitorID, "error", err)
				sleep(ctx, retryPause) // still holding the slot, which slows down the reading
			}
		})
	}
}

// handle runs one job. After an error the job is not acked, so Redis hands it out again later.
func (w *Worker) handle(ctx context.Context, job *queue.Delivery) error {
	m, err := w.load(ctx, job.MonitorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return w.jobs.Done(ctx, job.ID) // deleted or paused since it was queued
	}
	if err != nil {
		return fmt.Errorf("load monitor: %w", err)
	}

	checkedAt := time.Now()
	res := w.probe.Check(ctx, m.url, m.timeout, m.expectedStatus)
	if ctx.Err() != nil {
		return ctx.Err() // we are shutting down and cut the check off; the site is not down
	}

	if err := w.save(ctx, job, checkedAt, res); err != nil {
		return fmt.Errorf("save check: %w", err)
	}
	// Only now. If the worker dies before this line, the job runs again and save ignores it.
	return w.jobs.Done(ctx, job.ID)
}

type monitor struct {
	url            string
	timeout        time.Duration
	expectedStatus int
}

func (w *Worker) load(ctx context.Context, id uuid.UUID) (monitor, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var m monitor
	var timeoutMS int
	err := w.db.QueryRow(ctx, `
		SELECT url, timeout_ms, expected_status FROM monitors
		WHERE id = $1 AND is_delete = FALSE AND is_paused = FALSE`, id).
		Scan(&m.url, &timeoutMS, &m.expectedStatus)
	m.timeout = time.Duration(timeoutMS) * time.Millisecond
	return m, err
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
