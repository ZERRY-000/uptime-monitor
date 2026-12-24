import { useMemo } from 'react'
import { CartesianGrid, Line, LineChart, ReferenceArea, ResponsiveContainer, Tooltip, XAxis, YAxis, type TooltipContentProps } from 'recharts'

import { failureBands, loneRows, timeTicks, toRows, type ChartRow } from '@/lib/chart'
import { formatDateTime, formatLatency } from '@/lib/format'
import type { History } from '@/types'

const hourFmt = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' })
const dayFmt = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' })

interface Props {
  history: History
  intervalSeconds: number
  now: number // when the history was loaded: the right edge
}

export function LatencyChart({ history, intervalSeconds, now }: Props) {
  const { rows, lone, bands, domain, ticks } = useMemo(() => {
    const rows = toRows(history, intervalSeconds)
    // the whole range, even where there is nothing, so a gap at either end shows too
    const from = Math.min(now - history.hours * 3_600_000, rows[0]?.t ?? now)
    const to = Math.max(now, rows.at(-1)?.t ?? now)
    return { rows, lone: loneRows(rows), bands: failureBands(history), domain: [from, to], ticks: timeTicks(from, to) }
  }, [history, intervalSeconds, now])
  const tickFmt = history.hours <= 24 ? hourFmt : dayFmt

  return (
    <figure>
      <div className="h-64 text-xs" role="img" aria-label="Latency over time, with failed checks marked">
        <ResponsiveContainer>
          <LineChart data={rows} margin={{ top: 8, right: 8, bottom: 0, left: 0 }} accessibilityLayer={false}>
            <CartesianGrid vertical={false} stroke="var(--border)" />
            <XAxis
              dataKey="t"
              type="number"
              domain={domain}
              ticks={ticks}
              tickFormatter={(t: number) => tickFmt.format(t)}
              tick={{ fill: 'var(--muted-foreground)' }}
              stroke="var(--border)"
            />
            <YAxis width={64} unit=" ms" tick={{ fill: 'var(--muted-foreground)' }} axisLine={false} tickLine={false} />
            {/* the stroke keeps a single failed bucket visible on a phone */}
            {bands.map((b) => (
              <ReferenceArea
                key={b.from}
                x1={Math.max(b.from, domain[0])}
                x2={Math.min(b.to, domain[1])}
                fill="var(--chart-failed)"
                fillOpacity={0.3}
                stroke="var(--chart-failed)"
                strokeOpacity={0.6}
              />
            ))}
            <Tooltip filterNull={false} isAnimationActive={false} content={ChartTooltip} />
            <Line
              dataKey="latency"
              stroke="var(--chart-latency)"
              strokeWidth={2}
              isAnimationActive={false}
              dot={({ index, cx, cy }: { index?: number; cx?: number; cy?: number }) =>
                index !== undefined && lone.has(index) ? <circle key={index} cx={cx} cy={cy} r={2.5} fill="var(--chart-latency)" /> : <g key={index} />
              }
            />
          </LineChart>
        </ResponsiveContainer>
      </div>
      <figcaption className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
        <span className="flex items-center gap-1.5">
          <span className="h-0.5 w-4 bg-chart-latency" aria-hidden />
          Average latency
        </span>
        <span className="flex items-center gap-1.5">
          <span className="h-3 w-4 border border-chart-failed/60 bg-chart-failed/30" aria-hidden />
          Failed checks
        </span>
        <span>No line: nothing was checked, or every check failed</span>
      </figcaption>
    </figure>
  )
}

function ChartTooltip({ active, payload }: TooltipContentProps) {
  const row = payload?.[0]?.payload as ChartRow | undefined
  if (!active || !row) return null
  const { point } = row
  return (
    <div className="rounded-lg border bg-card px-3 py-2 text-sm shadow-md">
      <p className="text-muted-foreground">{formatDateTime(point?.time ?? row.t)}</p>
      {!point && <p>No checks</p>}
      {point && point.avg_latency_ms !== null && (
        <p>
          {formatLatency(point.avg_latency_ms)} average, {formatLatency(point.max_latency_ms)} slowest
        </p>
      )}
      {point && point.failures > 0 && (
        <p>
          {point.failures} of {point.checks} checks failed
        </p>
      )}
    </div>
  )
}
