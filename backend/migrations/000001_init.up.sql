CREATE TABLE monitors (
    id                   UUID PRIMARY KEY,
    name                 TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    url                  TEXT NOT NULL CHECK (char_length(url) <= 2048),
    interval_seconds     INTEGER NOT NULL DEFAULT 60 CHECK (interval_seconds BETWEEN 30 AND 86400),
    timeout_ms           INTEGER NOT NULL DEFAULT 10000 CHECK (timeout_ms BETWEEN 100 AND 30000),
    expected_status      INTEGER NOT NULL DEFAULT 200 CHECK (expected_status BETWEEN 100 AND 599),
    is_paused            BOOLEAN NOT NULL DEFAULT FALSE,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    next_check_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_delete            BOOLEAN NOT NULL DEFAULT FALSE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- the scheduler's query: which monitors are due?
CREATE INDEX monitors_due_idx ON monitors (next_check_at)
    WHERE is_delete = FALSE AND is_paused = FALSE;

CREATE TABLE checks (
    id           UUID PRIMARY KEY,
    monitor_id   UUID NOT NULL REFERENCES monitors (id),
    scheduled_at TIMESTAMPTZ NOT NULL, -- the round this check belongs to
    checked_at   TIMESTAMPTZ NOT NULL, -- when the worker really ran it
    is_up        BOOLEAN NOT NULL,
    status_code  INTEGER,              -- NULL: no HTTP answer (timeout, DNS, refused)
    latency_ms   INTEGER,
    error        TEXT,
    -- Redis can deliver a job twice; the second insert conflicts instead of counting twice
    CONSTRAINT checks_monitor_round_key UNIQUE (monitor_id, scheduled_at)
);

-- for deleting checks older than 30 days
CREATE INDEX checks_scheduled_at_idx ON checks (scheduled_at);

CREATE TABLE incidents (
    id                   UUID PRIMARY KEY,
    monitor_id           UUID NOT NULL REFERENCES monitors (id),
    cause                TEXT NOT NULL,
    started_at           TIMESTAMPTZ NOT NULL,
    resolved_at          TIMESTAMPTZ, -- NULL: still open
    down_notified_at     TIMESTAMPTZ,
    resolved_notified_at TIMESTAMPTZ
);

-- at most one open incident per monitor, however many workers see it fail
CREATE UNIQUE INDEX incidents_one_open_idx ON incidents (monitor_id) WHERE resolved_at IS NULL;
CREATE INDEX incidents_monitor_started_idx ON incidents (monitor_id, started_at DESC);
