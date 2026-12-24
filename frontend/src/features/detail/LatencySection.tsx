import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'

import { checksKey, getHistory } from '@/api'
import { EmptyState, ErrorState, Loading } from '@/components/states'
import { LatencyChart } from '@/features/detail/LatencyChart'
import { summarize } from '@/lib/chart'
import { formatLatency } from '@/lib/format'
import { cn } from '@/lib/utils'

const RANGES = [
  { key: '24h', label: '24 h', hours: 24 },
  { key: '7d', label: '7 d', hours: 7 * 24 },
  { key: '30d', label: '30 d', hours: 30 * 24 },
]

export function LatencySection({ id, intervalSeconds }: { id: string; intervalSeconds: number }) {
  const [params, setParams] = useSearchParams() // in the address, so a reload keeps the range
  const range = RANGES.find((r) => r.key === params.get('range')) ?? RANGES[0]
  const history = useQuery({
    queryKey: checksKey(id, range.hours),
    // loadedAt is the right edge of the graph
    queryFn: async () => ({ ...(await getHistory(id, range.hours)), loadedAt: Date.now() }),
    placeholderData: keepPreviousData, // no jump while another range loads
    refetchInterval: 30_000, // one bucket is 5 minutes or more
  })

  return (
    <section className="mb-6 rounded-xl border bg-card p-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-semibold">Latency</h2>
        <div role="group" aria-label="Time range" className="flex rounded-lg bg-muted p-0.5">
          {RANGES.map((r) => (
            <button
              key={r.key}
              type="button"
              aria-pressed={r === range}
              onClick={() => setParams({ range: r.key }, { replace: true })}
              className="rounded-md px-3 py-1 text-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/50 aria-pressed:bg-card aria-pressed:font-medium aria-pressed:shadow-sm"
            >
              {r.label}
            </button>
          ))}
        </div>
      </div>
      {history.data ? (
        history.data.points.length > 0 ? (
          <div className={cn(history.isPlaceholderData && 'opacity-50')}>
            <SummaryLine {...summarize(history.data.points)} />
            <LatencyChart history={history.data} intervalSeconds={intervalSeconds} now={history.data.loadedAt} />
          </div>
        ) : (
          <EmptyState title="No checks in this range" />
        )
      ) : history.isError ? (
        <ErrorState error={history.error} onRetry={() => void history.refetch()} />
      ) : (
        <Loading />
      )}
    </section>
  )
}

function SummaryLine({ checks, failures, avgLatency, maxLatency }: ReturnType<typeof summarize>) {
  return (
    <p className="mb-3 text-sm text-muted-foreground">
      Average {formatLatency(avgLatency)}, slowest {formatLatency(maxLatency)}. {failures.toLocaleString('en')} of{' '}
      {checks.toLocaleString('en')} checks failed.
    </p>
  )
}
