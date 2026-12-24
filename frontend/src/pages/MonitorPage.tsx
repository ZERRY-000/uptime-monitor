import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, ExternalLink } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'

import { getMonitor, isNotFound, monitorKey, MONITORS_KEY } from '@/api'
import { EmptyState, ErrorState, Loading, StaleNotice, TimeAgo } from '@/components/states'
import { Button } from '@/components/ui/button'
import { IncidentList } from '@/features/detail/IncidentList'
import { LatencySection } from '@/features/detail/LatencySection'
import { MonitorActions } from '@/features/monitors/MonitorActions'
import { DownNote, StateBadge } from '@/features/monitors/StateBadge'
import { formatDuration, formatLatency, formatUptime } from '@/lib/format'
import { POLL } from '@/lib/poll'
import { cn } from '@/lib/utils'
import type { Monitor } from '@/types'

export function MonitorPage() {
  const id = useParams().id!
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const monitor = useQuery({
    queryKey: monitorKey(id),
    queryFn: () => getMonitor(id),
    // coming from the dashboard, show what it already loaded
    placeholderData: () => queryClient.getQueryData<Monitor[]>(MONITORS_KEY)?.find((m) => m.id === id),
    ...POLL,
  })
  const m = monitor.data

  if (isNotFound(monitor.error)) {
    return (
      <EmptyState title="Monitor not found">
        <p className="text-sm text-muted-foreground">It may have been deleted.</p>
        <Button asChild variant="outline">
          <Link to="/">Back to all monitors</Link>
        </Button>
      </EmptyState>
    )
  }
  if (!m) return monitor.isError ? <ErrorState error={monitor.error} onRetry={() => void monitor.refetch()} /> : <Loading />

  return (
    <>
      <Link to="/" className="mb-3 inline-flex items-center gap-1 rounded-sm text-sm text-muted-foreground outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50">
        <ArrowLeft className="size-4" aria-hidden />
        All monitors
      </Link>
      {monitor.isError && <StaleNotice error={monitor.error} since={monitor.dataUpdatedAt} />}
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h1 className="text-xl font-semibold break-words">{m.name}</h1>
          <a href={m.url} target="_blank" rel="noreferrer" className="text-sm break-all text-muted-foreground underline-offset-4 hover:underline">
            {m.url}
            <ExternalLink className="ml-1 inline size-3.5" aria-label="(opens in a new tab)" />
          </a>
          <p className="mt-1 text-sm text-muted-foreground">
            Every {formatDuration(m.interval_seconds)}, expects {m.expected_status} within {m.timeout_ms.toLocaleString('en')} ms
          </p>
        </div>
        <div className="flex gap-1">
          <MonitorActions monitor={m} onDeleted={() => navigate('/', { replace: true })} />
        </div>
      </div>
      <dl className="mb-6 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <Stat label="State" className="col-span-2 lg:col-span-1">
          <StateBadge state={m.state} />
          {m.down_since && (
            <p className="text-xs font-normal text-muted-foreground">
              <DownNote monitor={m} since={m.down_since} />
            </p>
          )}
        </Stat>
        <Stat label="Uptime 24 h">{formatUptime(m.uptime_24h)}</Stat>
        <Stat label="Uptime 30 days">{formatUptime(m.uptime_30d)}</Stat>
        <Stat label="Latest latency">{formatLatency(m.last_latency_ms)}</Stat>
        <Stat label="Last check">{m.last_checked_at ? <TimeAgo time={m.last_checked_at} /> : 'never'}</Stat>
      </dl>
      <LatencySection id={id} intervalSeconds={m.interval_seconds} />
      <IncidentList id={id} />
    </>
  )
}

function Stat({ label, className, children }: { label: string; className?: string; children: ReactNode }) {
  return (
    <div className={cn('rounded-xl border bg-card px-4 py-3', className)}>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="mt-1 text-lg font-semibold">{children}</dd>
    </div>
  )
}
