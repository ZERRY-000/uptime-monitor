import { expect, test } from 'vitest'

import type { Monitor, State } from '@/types'
import { countStates, downFirst, fieldOfError } from './monitors'

const monitors = (['up', 'down', 'no_data', 'down', 'up'] as State[]).map((state, i) => ({ id: String(i), state }) as Monitor)

test('countStates', () => {
  expect(countStates(monitors)).toEqual({ up: 2, down: 2, paused: 0, no_data: 1 })
})

test('downFirst keeps the order within each part', () => {
  expect(downFirst(monitors).map((m) => m.id)).toEqual(['1', '3', '0', '2', '4'])
})

test('fieldOfError', () => {
  expect(fieldOfError('interval_seconds must be 30 to 86400')).toBe('interval_seconds')
  expect(fieldOfError('url must be a full http:// or https:// address')).toBe('url')
  expect(fieldOfError('invalid request body')).toBeNull()
})
