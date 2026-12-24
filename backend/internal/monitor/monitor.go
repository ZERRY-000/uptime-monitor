// Package monitor is the API for monitors and their results: handler -> service -> repository.
package monitor

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("monitor not found")

type State string

const (
	StateUp     State = "up"
	StateDown   State = "down"    // an incident is open; one or two failures don't count yet
	StatePaused State = "paused"  // wins over the others: nothing is being checked
	StateNoData State = "no_data" // never checked
)

// Settings are the fields the user chooses.
type Settings struct {
	Name            string `json:"name"`
	URL             string `json:"url"`
	IntervalSeconds int    `json:"interval_seconds"`
	TimeoutMS       int    `json:"timeout_ms"`
	ExpectedStatus  int    `json:"expected_status"`
}

// Monitor is one monitor with its summary for the dashboard. Pointers are null without data.
type Monitor struct {
	ID uuid.UUID `json:"id"`
	Settings
	State         State      `json:"state"`
	DownSince     *time.Time `json:"down_since"` // start of the open incident
	Uptime24h     *float64   `json:"uptime_24h"` // percent, 0 to 100
	Uptime30d     *float64   `json:"uptime_30d"`
	LastLatencyMS *int       `json:"last_latency_ms"` // null too when the last check got no answer
	LastCheckedAt *time.Time `json:"last_checked_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Point is every check of one stretch of time, summed up for the graph.
type Point struct {
	Time         time.Time `json:"time"` // start of the stretch
	Checks       int       `json:"checks"`
	Failures     int       `json:"failures"`
	AvgLatencyMS *float64  `json:"avg_latency_ms"` // of the checks that passed; null if none did
	MaxLatencyMS *int      `json:"max_latency_ms"`
}

type History struct {
	Hours         int     `json:"hours"`
	BucketSeconds int     `json:"bucket_seconds"`
	Points        []Point `json:"points"` // oldest first; stretches without checks are left out
}

type Incident struct {
	ID         uuid.UUID  `json:"id"`
	Cause      string     `json:"cause"`
	StartedAt  time.Time  `json:"started_at"`
	ResolvedAt *time.Time `json:"resolved_at"` // null: still open
}
