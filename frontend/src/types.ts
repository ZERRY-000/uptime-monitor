// What the Go API sends (backend/internal/monitor/monitor.go). Times are UTC, RFC 3339.

export interface User {
  email: string
}

export type State = 'up' | 'down' | 'paused' | 'no_data'

/** The fields the user chooses. PUT replaces all of them. */
export interface MonitorSettings {
  name: string
  url: string
  interval_seconds: number
  timeout_ms: number
  expected_status: number
}

export interface Monitor extends MonitorSettings {
  id: string
  state: State
  down_since: string | null // start of the open incident; can be set while paused
  uptime_24h: number | null // percent, not rounded; null without checks
  uptime_30d: number | null
  last_latency_ms: number | null // null too when the last check got no answer
  last_checked_at: string | null
  created_at: string
  updated_at: string
}

/** Every check of one stretch of time ("bucket"), summed up for the graph. */
export interface Point {
  time: string // start of the bucket
  checks: number
  failures: number
  avg_latency_ms: number | null // of the checks that passed; null if none did
  max_latency_ms: number | null
}

export interface History {
  hours: number
  bucket_seconds: number
  points: Point[] // oldest first; buckets without checks are left out
}

export interface Incident {
  id: string
  cause: string
  started_at: string
  resolved_at: string | null // null: still open
}
