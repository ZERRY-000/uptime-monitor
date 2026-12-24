import type { Monitor, MonitorSettings, State } from '@/types'

export const STATE_LABEL: Record<State, string> = { up: 'Up', down: 'Down', paused: 'Paused', no_data: 'No data' }

export function countStates(monitors: Monitor[]): Record<State, number> {
  const counts = { up: 0, down: 0, paused: 0, no_data: 0 }
  for (const m of monitors) counts[m.state]++
  return counts
}

/** Down ones first; the rest keep the API's order (oldest first). */
export function downFirst(monitors: Monitor[]): Monitor[] {
  return monitors.toSorted((a, b) => Number(b.state === 'down') - Number(a.state === 'down'))
}

const FIELDS: (keyof MonitorSettings)[] = ['name', 'url', 'interval_seconds', 'timeout_ms', 'expected_status']

/** The API's validation messages start with the field's name; null for any other message. */
export function fieldOfError(message: string): keyof MonitorSettings | null {
  return FIELDS.find((f) => message.startsWith(`${f} `)) ?? null
}
