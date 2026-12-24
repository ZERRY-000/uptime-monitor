/** Seconds as the two biggest units: "45s", "2m 5s", "3h 12m", "2d 4h". */
export function formatDuration(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const units: [number, string][] = [
    [Math.floor(s / 86400), 'd'],
    [Math.floor(s / 3600) % 24, 'h'],
    [Math.floor(s / 60) % 60, 'm'],
    [s % 60, 's'],
  ]
  const first = units.findIndex(([n]) => n > 0)
  if (first === -1) return '0s'
  return units
    .slice(first, first + 2)
    .filter(([n]) => n > 0)
    .map(([n, unit]) => n + unit)
    .join(' ')
}

/** From one time to another, or to `now` while it is still going on. */
export function formatSpan(from: string, to: string | null, now: number): string {
  return formatDuration(((to ? Date.parse(to) : now) - Date.parse(from)) / 1000)
}

export function formatAgo(time: string, now: number): string {
  const seconds = (now - Date.parse(time)) / 1000
  return seconds < 1 ? 'just now' : `${formatDuration(seconds)} ago`
}

/** Rounds down, so 99.999 never reads as a perfect "100%". */
export function formatUptime(percent: number | null): string {
  if (percent === null) return '–'
  if (percent >= 100) return '100%'
  // the small extra undoes float noise: 0.29 * 100 is 28.999999999999996
  return `${(Math.floor(percent * 100 + 1e-6) / 100).toFixed(2)}%`
}

export function formatLatency(ms: number | null): string {
  return ms === null ? '–' : `${Math.round(ms).toLocaleString('en')} ms`
}

const dateTime = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
})

/** In the browser's time zone: "24 Dec 2026, 16:38". */
export const formatDateTime = (time: string | number) => dateTime.format(new Date(time))
