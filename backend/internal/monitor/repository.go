package monitor

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db} }

// LATERAL runs the subquery once per monitor, so each one reads only its own checks through
// the (monitor_id, scheduled_at) index.
const selectMonitors = `
SELECT m.id, m.name, m.url, m.interval_seconds, m.timeout_ms, m.expected_status,
       CASE WHEN m.is_paused THEN 'paused'
            WHEN i.started_at IS NOT NULL THEN 'down'
            WHEN last.checked_at IS NULL THEN 'no_data'
            ELSE 'up' END,
       i.started_at, up.day, up.month, last.latency_ms, last.checked_at, m.created_at, m.updated_at
FROM monitors m
LEFT JOIN incidents i ON i.monitor_id = m.id AND i.resolved_at IS NULL -- at most one: incidents_one_open_idx
LEFT JOIN LATERAL (
    SELECT latency_ms, checked_at FROM checks
    WHERE monitor_id = m.id
    ORDER BY scheduled_at DESC LIMIT 1
) last ON TRUE
CROSS JOIN LATERAL (
    -- NULLIF: without checks the answer is NULL, not a division by zero
    SELECT (100.0 * count(*) FILTER (WHERE is_up) / NULLIF(count(*), 0))::float8 AS month,
           (100.0 * count(*) FILTER (WHERE is_up AND scheduled_at >= now() - interval '24 hours')
                  / NULLIF(count(*) FILTER (WHERE scheduled_at >= now() - interval '24 hours'), 0))::float8 AS day
    FROM checks
    WHERE monitor_id = m.id AND scheduled_at >= now() - interval '30 days'
) up
WHERE m.is_delete = FALSE`

func scanMonitor(row pgx.CollectableRow) (Monitor, error) {
	var m Monitor
	err := row.Scan(&m.ID, &m.Name, &m.URL, &m.IntervalSeconds, &m.TimeoutMS, &m.ExpectedStatus,
		&m.State, &m.DownSince, &m.Uptime24h, &m.Uptime30d, &m.LastLatencyMS, &m.LastCheckedAt,
		&m.CreatedAt, &m.UpdatedAt)
	return m, err
}

// List returns every monitor, oldest first.
func (r *Repository) List(ctx context.Context) ([]Monitor, error) {
	rows, err := r.db.Query(ctx, selectMonitors+` ORDER BY m.id`) // UUID v7 sorts by creation time
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMonitor)
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Monitor, error) {
	rows, err := r.db.Query(ctx, selectMonitors+` AND m.id = $1`, id)
	if err != nil {
		return Monitor{}, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, scanMonitor)
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	return m, err
}

// Exists returns ErrNotFound for a missing or deleted monitor.
func (r *Repository) Exists(ctx context.Context, id uuid.UUID) error {
	return r.one(ctx, `SELECT 1 FROM monitors WHERE id = $1 AND is_delete = FALSE`, id)
}

func (r *Repository) Create(ctx context.Context, id uuid.UUID, s Settings) error {
	// next_check_at defaults to now(), so the first check comes right away
	_, err := r.db.Exec(ctx, `
		INSERT INTO monitors (id, name, url, interval_seconds, timeout_ms, expected_status)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		id, s.Name, s.URL, s.IntervalSeconds, s.TimeoutMS, s.ExpectedStatus)
	return err
}

func (r *Repository) Update(ctx context.Context, id uuid.UUID, s Settings) error {
	// on the right of SET, columns still have their old values
	return r.one(ctx, `
		UPDATE monitors
		SET name = $2, url = $3, interval_seconds = $4, timeout_ms = $5, expected_status = $6,
		    next_check_at = CASE WHEN url <> $3 OR interval_seconds <> $4 THEN now() ELSE next_check_at END,
		    updated_at = now()
		WHERE id = $1 AND is_delete = FALSE`,
		id, s.Name, s.URL, s.IntervalSeconds, s.TimeoutMS, s.ExpectedStatus)
}

// SetPaused pauses or resumes. Only a real resume makes the monitor due now, so repeating
// the call changes nothing.
func (r *Repository) SetPaused(ctx context.Context, id uuid.UUID, paused bool) error {
	return r.one(ctx, `
		UPDATE monitors
		SET next_check_at = CASE WHEN is_paused AND NOT $2 THEN now() ELSE next_check_at END,
		    updated_at = CASE WHEN is_paused <> $2 THEN now() ELSE updated_at END,
		    is_paused = $2
		WHERE id = $1 AND is_delete = FALSE`, id, paused)
}

// Delete only marks the row; its checks and incidents stay.
func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.one(ctx, `
		UPDATE monitors SET is_delete = TRUE, updated_at = now()
		WHERE id = $1 AND is_delete = FALSE`, id)
}

func (r *Repository) Points(ctx context.Context, id uuid.UUID, last, bucket time.Duration) ([]Point, error) {
	// date_bin rounds a time down to the start of its bucket
	rows, err := r.db.Query(ctx, `
		SELECT date_bin($3::interval, scheduled_at, TIMESTAMPTZ '2000-01-01 00:00:00Z') AS start,
		       count(*), count(*) FILTER (WHERE NOT is_up),
		       (avg(latency_ms) FILTER (WHERE is_up))::float8, max(latency_ms) FILTER (WHERE is_up)
		FROM checks
		WHERE monitor_id = $1 AND scheduled_at >= now() - $2::interval
		GROUP BY start ORDER BY start`, id, last, bucket)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Point])
}

// Incidents returns the newest ones first.
func (r *Repository) Incidents(ctx context.Context, id uuid.UUID, limit int) ([]Incident, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, cause, started_at, resolved_at FROM incidents
		WHERE monitor_id = $1
		ORDER BY started_at DESC LIMIT $2`, id, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Incident])
}

// one runs a statement that must match one monitor; matching none is ErrNotFound.
func (r *Repository) one(ctx context.Context, sql string, args ...any) error {
	tag, err := r.db.Exec(ctx, sql, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
