import { describe, expect, test } from 'vitest'

import { formatAgo, formatDuration, formatLatency, formatSpan, formatUptime } from './format'

test.each([
  [0, '0s'],
  [-5, '0s'],
  [45.9, '45s'],
  [60, '1m'],
  [125, '2m 5s'],
  [3600, '1h'],
  [3605, '1h'], // the 5 s are too small to matter
  [11_520, '3h 12m'],
  [86_400 * 2 + 3600 * 4 + 59, '2d 4h'],
])('formatDuration(%d) is %s', (seconds, want) => {
  expect(formatDuration(seconds)).toBe(want)
})

test.each([
  [null, '–'],
  [100, '100%'],
  [99.99999, '99.99%'],
  [99.16666666666667, '99.16%'],
  [0.29, '0.29%'],
  [0, '0.00%'],
])('formatUptime(%s) is %s', (percent, want) => {
  expect(formatUptime(percent)).toBe(want)
})

test('formatLatency', () => {
  expect(formatLatency(null)).toBe('–')
  expect(formatLatency(0)).toBe('0 ms')
  expect(formatLatency(1234.5)).toBe('1,235 ms')
})

describe('times', () => {
  const now = Date.parse('2026-12-24T10:00:00Z')

  test('an open incident lasts until now', () => {
    expect(formatSpan('2026-12-24T08:30:00Z', null, now)).toBe('1h 30m')
    expect(formatSpan('2026-12-24T08:30:00Z', '2026-12-24T08:35:00Z', now)).toBe('5m')
  })

  test('formatAgo, also when the clocks differ a little', () => {
    expect(formatAgo('2026-12-24T09:59:48Z', now)).toBe('12s ago')
    expect(formatAgo('2026-12-24T10:00:03Z', now)).toBe('just now')
  })
})
