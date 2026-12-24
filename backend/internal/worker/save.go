package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"uptime-monitor/internal/probe"
	"uptime-monitor/internal/queue"
)

const failuresToOpen = 3 // in a row

// save stores the result and updates the monitor's state, all or nothing. Saving the same round
// twice changes nothing.
func (w *Worker) save(ctx context.Context, job *queue.Delivery, checkedAt time.Time, res probe.Result) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return pgx.BeginFunc(ctx, w.db, func(tx pgx.Tx) error {
		// FOR UPDATE locks the monitor's row until the transaction ends. Another worker saving a
		// round of the same monitor waits here, then reads the failures that we wrote.
		var failures int
		err := tx.QueryRow(ctx, `
			SELECT consecutive_failures FROM monitors
			WHERE id = $1 AND is_delete = FALSE AND is_paused = FALSE
			FOR UPDATE`, job.MonitorID).Scan(&failures)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // deleted or paused during the check
		}
		if err != nil {
			return fmt.Errorf("lock monitor: %w", err)
		}

		inserted, err := insertCheck(ctx, tx, job, checkedAt, res)
		if err != nil {
			return fmt.Errorf("insert check: %w", err)
		}
		if !inserted {
			return nil // a repeated job, already counted
		}

		// Rounds can finish out of order: a slow round 1 after a quick round 2. The newer one
		// has set the state already, so the older one only adds its row to the history.
		var newer bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM checks WHERE monitor_id = $1 AND scheduled_at > $2)`,
			job.MonitorID, job.ScheduledAt).Scan(&newer); err != nil {
			return fmt.Errorf("look for a newer round: %w", err)
		}
		if newer {
			return nil
		}

		if res.Up {
			return recordUp(ctx, tx, job.MonitorID, checkedAt)
		}
		return recordDown(ctx, tx, job.MonitorID, checkedAt, failures+1, res.Error)
	})
}

// insertCheck reports false if this round was saved before.
func insertCheck(ctx context.Context, tx pgx.Tx, job *queue.Delivery, checkedAt time.Time, res probe.Result) (bool, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return false, err
	}
	var status, latencyMS *int // NULL without an HTTP answer
	if res.Status != 0 {
		ms := int(res.Latency.Milliseconds())
		status, latencyMS = &res.Status, &ms
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO checks (id, monitor_id, scheduled_at, checked_at, is_up, status_code, latency_ms, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''))
		ON CONFLICT (monitor_id, scheduled_at) DO NOTHING`,
		id, job.MonitorID, job.ScheduledAt, checkedAt, res.Up, status, latencyMS, res.Error)
	return tag.RowsAffected() == 1, err
}

func recordUp(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, checkedAt time.Time) error {
	if _, err := tx.Exec(ctx, `
		UPDATE monitors SET consecutive_failures = 0
		WHERE id = $1 AND is_delete = FALSE AND consecutive_failures > 0`, monitorID); err != nil {
		return fmt.Errorf("reset failures: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE incidents SET resolved_at = $2
		WHERE monitor_id = $1 AND resolved_at IS NULL`, monitorID, checkedAt)
	if err != nil {
		return fmt.Errorf("resolve incident: %w", err)
	}
	if tag.RowsAffected() > 0 {
		slog.Info("incident resolved", "monitor_id", monitorID)
	}
	return nil
}

func recordDown(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, checkedAt time.Time, failures int, cause string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE monitors SET consecutive_failures = $2
		WHERE id = $1 AND is_delete = FALSE`, monitorID, failures); err != nil {
		return fmt.Errorf("count failure: %w", err)
	}
	if failures < failuresToOpen {
		return nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	// The site went down at the first of the three failures, so that is where the incident
	// starts. From the 4th failure on, the open incident conflicts and nothing happens.
	tag, err := tx.Exec(ctx, `
		INSERT INTO incidents (id, monitor_id, cause, started_at)
		VALUES ($1, $2, $3, COALESCE((
			SELECT checked_at FROM checks WHERE monitor_id = $2
			ORDER BY scheduled_at DESC OFFSET $4 LIMIT 1), $5))
		ON CONFLICT (monitor_id) WHERE resolved_at IS NULL DO NOTHING`,
		id, monitorID, cause, failuresToOpen-1, checkedAt)
	if err != nil {
		return fmt.Errorf("open incident: %w", err)
	}
	if tag.RowsAffected() > 0 {
		slog.Info("incident opened", "monitor_id", monitorID, "cause", cause)
	}
	return nil
}
