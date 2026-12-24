import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'

import { TimeAgo } from '@/components/states'
import { MonitorActions } from '@/features/monitors/MonitorActions'
import { DownNote, StateBadge } from '@/features/monitors/StateBadge'
import { formatLatency, formatUptime } from '@/lib/format'
import type { Monitor } from '@/types'

const COLUMNS = 'md:grid md:grid-cols-[minmax(0,1fr)_8rem_5rem_5rem_5.5rem_7rem_7.5rem] md:items-center md:gap-3'

/** A table on wide screens, cards on phones. */
export function MonitorList({ monitors }: { monitors: Monitor[] }) {
  return (
    <div className="md:overflow-hidden md:rounded-xl md:border md:bg-card">
      <div aria-hidden className={`hidden border-b bg-muted/50 px-4 py-2 text-xs font-medium text-muted-foreground ${COLUMNS}`}>
        <span>Monitor</span>
        <span>State</span>
        <span>24 h</span>
        <span>30 days</span>
        <span>Latency</span>
        <span>Last check</span>
      </div>
      <ul className="flex flex-col gap-3 md:block md:divide-y">
        {monitors.map((m) => (
          <MonitorRow key={m.id} monitor={m} />
        ))}
      </ul>
    </div>
  )
}

function MonitorRow({ monitor: m }: { monitor: Monitor }) {
  return (
    <li className={`rounded-xl border bg-card p-4 md:rounded-none md:border-x-0 md:border-b-0 md:py-3 ${COLUMNS}`}>
      <div className="min-w-0">
        <Link to={`/monitors/${m.id}`} className="block truncate rounded-sm font-medium underline-offset-4 outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50">
          {m.name}
        </Link>
        <p className="truncate text-sm text-muted-foreground" title={m.url}>
          {m.url}
        </p>
      </div>
      <dl className="mt-3 grid grid-cols-2 gap-x-4 gap-y-2 text-sm tabular-nums md:contents">
        <Cell label="State" className="col-span-2 md:col-span-1">
          <StateBadge state={m.state} />
          {m.down_since && (
            <span className="ml-2 text-xs text-muted-foreground md:ml-0 md:block">
              <DownNote monitor={m} since={m.down_since} />
            </span>
          )}
        </Cell>
        <Cell label="Uptime 24 h">{formatUptime(m.uptime_24h)}</Cell>
        <Cell label="Uptime 30 days">{formatUptime(m.uptime_30d)}</Cell>
        <Cell label="Latency">{formatLatency(m.last_latency_ms)}</Cell>
        <Cell label="Last check">{m.last_checked_at ? <TimeAgo time={m.last_checked_at} /> : 'never'}</Cell>
      </dl>
      <div className="mt-3 flex justify-end gap-1 border-t pt-2 md:mt-0 md:border-0 md:pt-0">
        <MonitorActions monitor={m} />
      </div>
    </li>
  )
}

function Cell({ label, className, children }: { label: string; className?: string; children: ReactNode }) {
  return (
    <div className={className}>
      <dt className="text-xs text-muted-foreground md:sr-only">{label}</dt>
      <dd>{children}</dd>
    </div>
  )
}
