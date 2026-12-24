// Turns the API's points into what the latency graph draws. Times are in ms.
import type { History, Point } from '@/types'

export interface ChartRow {
  t: number // middle of the bucket
  latency: number | null // null breaks the line
  point: Point | null // null: a stretch without checks
}

/**
 * One row per point, plus an empty row wherever checks are missing, so the line stops there.
 * The API leaves out empty buckets, but a monitor checked less often than once per bucket has
 * those all the time: it is only a gap when a check should have come in between.
 */
export function toRows({ points, bucket_seconds }: History, intervalSeconds: number): ChartRow[] {
  const bucket = bucket_seconds * 1000
  const longest = bucket + intervalSeconds * 1000
  const rows: ChartRow[] = []
  let previous: number | null = null
  for (const point of points) {
    const t = Date.parse(point.time) + bucket / 2
    if (previous !== null && t - previous > longest) rows.push({ t: (previous + t) / 2, latency: null, point: null })
    rows.push({ t, latency: point.avg_latency_ms, point })
    previous = t
  }
  return rows
}

/** Indexes of the rows with a latency but none beside them: a line can't show those, a dot can. */
export function loneRows(rows: ChartRow[]): Set<number> {
  const empty = (i: number) => (rows[i]?.latency ?? null) === null
  return new Set(rows.map((_, i) => i).filter((i) => !empty(i) && empty(i - 1) && empty(i + 1)))
}

export interface Band {
  from: number
  to: number
}

/** The stretches with failed checks; buckets right after each other become one. */
export function failureBands({ points, bucket_seconds }: History): Band[] {
  const bucket = bucket_seconds * 1000
  const bands: Band[] = []
  for (const p of points) {
    if (p.failures === 0) continue
    const from = Date.parse(p.time)
    const last = bands.at(-1)
    if (last?.to === from) last.to = from + bucket
    else bands.push({ from, to: from + bucket })
  }
  return bands
}

export interface Summary {
  checks: number
  failures: number
  avgLatency: number | null // of every check that passed
  maxLatency: number | null
}

export function summarize(points: Point[]): Summary {
  let checks = 0
  let failures = 0
  let latencySum = 0
  let maxLatency: number | null = null
  for (const p of points) {
    checks += p.checks
    failures += p.failures
    latencySum += (p.avg_latency_ms ?? 0) * (p.checks - p.failures)
    if (p.max_latency_ms !== null) maxLatency = Math.max(maxLatency ?? 0, p.max_latency_ms)
  }
  const passed = checks - failures
  return { checks, failures, avgLatency: passed > 0 ? latencySum / passed : null, maxLatency }
}

/** Round local times for the axis: every 4 hours within a day, else midnights (at most about 7). */
export function timeTicks(from: number, to: number): number[] {
  const days = (to - from) / 86_400_000
  const stepHours = days <= 1.5 ? 4 : 24 * Math.ceil(days / 7)
  const tick = new Date(from)
  tick.setHours(0, 0, 0, 0)
  const ticks: number[] = []
  // setHours rather than adding ms, so a clock change doesn't shift the ticks
  for (; tick.getTime() <= to; tick.setHours(tick.getHours() + stepHours)) {
    if (tick.getTime() >= from) ticks.push(tick.getTime())
  }
  return ticks
}
