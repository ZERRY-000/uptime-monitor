import { useQuery } from '@tanstack/react-query'

import { incidentsKey, listIncidents } from '@/api'
import { EmptyState, ErrorState, Loading } from '@/components/states'
import { useNow } from '@/hooks/useNow'
import { formatDateTime, formatSpan } from '@/lib/format'
import { POLL } from '@/lib/poll'

export function IncidentList({ id }: { id: string }) {
  const incidents = useQuery({ queryKey: incidentsKey(id), queryFn: () => listIncidents(id), ...POLL })
  const now = useNow()

  return (
    <section>
      <h2 className="mb-3 font-semibold">Incidents</h2>
      {incidents.data ? (
        incidents.data.length > 0 ? (
          <ul className="divide-y rounded-xl border bg-card">
            {incidents.data.map((i) => (
              <li key={i.id} className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3 text-sm">
                <div className="min-w-0">
                  <p className="font-medium break-words">{i.cause}</p>
                  <p className="text-muted-foreground">
                    {formatDateTime(i.started_at)} – {i.resolved_at ? formatDateTime(i.resolved_at) : 'now'}
                  </p>
                </div>
                <p className="tabular-nums">
                  {!i.resolved_at && <span className="mr-2 rounded-full bg-down/10 px-2 py-0.5 font-medium text-down">Ongoing</span>}
                  {formatSpan(i.started_at, i.resolved_at, now)}
                </p>
              </li>
            ))}
          </ul>
        ) : (
          <EmptyState title="No incidents">
            <p className="text-sm text-muted-foreground">Three failed checks in a row open one.</p>
          </EmptyState>
        )
      ) : incidents.isError ? (
        <ErrorState error={incidents.error} onRetry={() => void incidents.refetch()} />
      ) : (
        <Loading />
      )}
    </section>
  )
}
