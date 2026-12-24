import { expect, test } from 'vitest'

import type { History, Point } from '@/types'
import { failureBands, loneRows, summarize, timeTicks, toRows } from './chart'

const START = Date.parse('2026-12-24T00:00:00Z')
const MIN = 60_000

function point(minute: number, avg: number | null, checks = 5, failures = avg === null ? checks : 0): Point {
  return { time: new Date(START + minute * MIN).toISOString(), checks, failures, avg_latency_ms: avg, max_latency_ms: avg }
}
const history = (...points: Point[]): History => ({ hours: 24, bucket_seconds: 300, points })
const latencies = (h: History, interval: number) => toRows(h, interval).map((r) => r.latency)

test('toRows breaks the line where checks are missing', () => {
  expect(latencies(history(point(0, 100), point(5, 110), point(20, 120)), 60)).toEqual([100, 110, null, 120])
})

test('toRows sees no gap when checks are further apart than a bucket', () => {
  expect(latencies(history(point(0, 100), point(60, 110), point(180, 120)), 3600)).toEqual([100, 110, null, 120])
})

test('toRows breaks the line where every check failed', () => {
  const rows = toRows(history(point(0, 100), point(5, null), point(10, 120)), 60)
  expect(rows.map((r) => r.latency)).toEqual([100, null, 120])
  expect(rows[1].point?.failures).toBe(5) // not a gap: the tooltip can still say it failed
})

test('loneRows', () => {
  const rows = toRows(history(point(0, 100), point(5, null), point(10, 120), point(15, 130), point(60, 140)), 60)
  expect([...loneRows(rows)]).toEqual([0, 5])
})

test('failureBands joins neighbours only', () => {
  const h = history(point(0, 100), point(5, null), point(10, 90, 5, 1), point(15, 100), point(30, null))
  expect(failureBands(h)).toEqual([
    { from: START + 5 * MIN, to: START + 15 * MIN },
    { from: START + 30 * MIN, to: START + 35 * MIN },
  ])
})

test('summarize weighs each bucket by its passed checks', () => {
  expect(summarize([point(0, 100, 4, 1), point(5, 200, 1), point(10, null, 2)])).toEqual({
    checks: 7,
    failures: 3,
    avgLatency: 125,
    maxLatency: 200,
  })
  expect(summarize([])).toEqual({ checks: 0, failures: 0, avgLatency: null, maxLatency: null })
})

test('timeTicks are round local times inside the range', () => {
  const to = new Date(2026, 11, 24, 16, 38).getTime()
  const day = timeTicks(to - 24 * 60 * MIN, to).map((t) => new Date(t))
  expect(day.map((d) => d.getHours())).toEqual([20, 0, 4, 8, 12, 16])

  const month = timeTicks(to - 30 * 24 * 60 * MIN, to).map((t) => new Date(t))
  expect(month.length).toBeLessThanOrEqual(7)
  expect(month.every((d) => d.getHours() === 0)).toBe(true)
})
