package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"uptime-monitor/internal/discord"
)

const (
	alertEvery   = 5 * time.Second // how often to look for incidents that nobody was told about
	maxBackoff   = 5 * time.Minute
	alertLockKey = 0x757074696d65 // "uptime"; any number works if all workers use the same one
)

// Alerter tells Discord about incidents. The incidents table is its to-do list: an alert is
// waiting while its notified column is NULL. So nothing is lost if Discord or a worker is down.
type Alerter struct {
	db    *pgxpool.Pool
	send  func(ctx context.Context, text string) error
	every time.Duration
}

func NewAlerter(db *pgxpool.Pool, w *discord.Webhook) *Alerter {
	return &Alerter{db: db, send: w.Send, every: alertEvery}
}

// Run works until ctx is cancelled. Every worker calls it, but only the one that holds the lock
// sends; the others keep trying to get the lock, in case that one dies.
func (a *Alerter) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := a.lead(ctx); err != nil && ctx.Err() == nil {
			slog.Error("alerts stopped, will retry", "error", err)
		}
		sleep(ctx, a.every)
	}
}

// lead sends alerts for as long as it holds the lock. It returns at once if another worker has it.
func (a *Alerter) lead(ctx context.Context) error {
	conn, err := a.db.Acquire(ctx)
	if err != nil {
		return err
	}
	// An advisory lock is just a number that one connection at a time can hold. Postgres frees it
	// when the connection ends, also if the worker crashes. So close the connection here:
	// back in the pool it would keep the lock.
	defer func() {
		_ = conn.Conn().Close(context.WithoutCancel(ctx))
		conn.Release()
	}()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, int64(alertLockKey)).Scan(&locked); err != nil || !locked {
		return err
	}

	failed := 0 // in a row
	for ctx.Err() == nil {
		// Everything goes through conn: if it breaks, the lock is gone and this fails too.
		err := a.sendWaiting(ctx, conn.Conn())
		if conn.Conn().IsClosed() {
			return err
		}
		wait := a.every
		if err != nil {
			failed++
			wait = backoff(a.every, failed, err)
			slog.Error("alert not sent, will retry", "error", err, "retry_in", wait)
		} else {
			failed = 0
		}
		// keep the lock while waiting, so no other worker sends during a rate limit
		sleep(ctx, wait)
	}
	return nil
}

// backoff doubles the wait after each failure, up to maxBackoff. A rate limit can ask for more.
func backoff(base time.Duration, failed int, err error) time.Duration {
	wait := min(base<<min(failed-1, 10), maxBackoff)
	var limit *discord.RateLimitError
	if errors.As(err, &limit) {
		wait = max(wait, limit.RetryAfter)
	}
	return wait
}

type alert struct {
	IncidentID uuid.UUID
	Name       string
	Cause      string
	StartedAt  time.Time
	ResolvedAt *time.Time
	DownSent   bool
}

// sendWaiting sends every waiting alert, oldest first.
func (a *Alerter) sendWaiting(ctx context.Context, conn *pgx.Conn) error {
	alerts, err := waiting(ctx, conn)
	if err != nil {
		return fmt.Errorf("find alerts: %w", err)
	}
	var rejected error
	for _, al := range alerts {
		err := a.tell(ctx, conn, al)
		if errors.Is(err, discord.ErrRejected) {
			rejected = err // only this message is the problem; the others can go
			continue
		}
		if err != nil {
			return err
		}
	}
	return rejected
}

func waiting(ctx context.Context, conn *pgx.Conn) ([]alert, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	// The 24 hours: turning alerts on for the first time must not send the whole history.
	rows, err := conn.Query(ctx, `
		SELECT i.id, m.name, i.cause, i.started_at, i.resolved_at, i.down_notified_at IS NOT NULL
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		WHERE m.is_delete = FALSE
		  AND (i.down_notified_at IS NULL OR (i.resolved_at IS NOT NULL AND i.resolved_notified_at IS NULL))
		  AND (i.resolved_at IS NULL OR i.resolved_at > now() - interval '24 hours')
		ORDER BY i.started_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[alert])
}

// tell sends what is still unsent about one incident: down, recovered, or both.
func (a *Alerter) tell(ctx context.Context, conn *pgx.Conn, al alert) error {
	name := discord.Escape(al.Name)
	if !al.DownSent {
		// Discord shows <t:...:f> as date and time in each reader's own time zone
		text := fmt.Sprintf("🔴 **%s** is down\nCause: %s\nSince: <t:%d:f>", name, discord.Escape(al.Cause), al.StartedAt.Unix())
		if err := a.sendAndMark(ctx, conn, text,
			`UPDATE incidents SET down_notified_at = now() WHERE id = $1`, al.IncidentID); err != nil {
			return err
		}
	}
	if al.ResolvedAt == nil {
		return nil
	}
	text := fmt.Sprintf("🟢 **%s** is up again\nDown for %s", name, al.ResolvedAt.Sub(al.StartedAt).Round(time.Second))
	return a.sendAndMark(ctx, conn, text,
		`UPDATE incidents SET resolved_notified_at = now() WHERE id = $1`, al.IncidentID)
}

// sendAndMark marks after sending. A crash in between sends the alert twice; the other way
// round it might never be sent.
func (a *Alerter) sendAndMark(ctx context.Context, conn *pgx.Conn, text, mark string, id uuid.UUID) error {
	// a message on its way is finished and marked, even if the worker is told to stop now
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGrace)
	defer cancel()
	if err := a.send(ctx, text); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, mark, id); err != nil {
		return fmt.Errorf("mark alert as sent: %w", err)
	}
	return nil
}
