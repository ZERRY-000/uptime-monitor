import { useQuery } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { useState } from 'react'

import { listMonitors, MONITORS_KEY } from '@/api'
import { EmptyState, ErrorState, Loading, StaleNotice } from '@/components/states'
import { Button } from '@/components/ui/button'
import { MonitorFormDialog } from '@/features/monitors/MonitorFormDialog'
import { MonitorList } from '@/features/monitors/MonitorList'
import { SummaryBar } from '@/features/monitors/SummaryBar'
import { POLL } from '@/lib/poll'
import { downFirst } from '@/lib/monitors'

export function DashboardPage() {
  const [adding, setAdding] = useState(false)
  const monitors = useQuery({ queryKey: MONITORS_KEY, queryFn: listMonitors, ...POLL })
  const addButton = (
    <Button onClick={() => setAdding(true)}>
      <Plus aria-hidden />
      Add monitor
    </Button>
  )

  return (
    <>
      <div className="mb-4 flex items-center justify-between">
        <h1 className="text-xl font-semibold">Monitors</h1>
        {Boolean(monitors.data?.length) && addButton}
      </div>
      {monitors.isError && monitors.data && <StaleNotice error={monitors.error} since={monitors.dataUpdatedAt} />}
      {monitors.data ? (
        monitors.data.length > 0 ? (
          <>
            <SummaryBar monitors={monitors.data} />
            <MonitorList monitors={downFirst(monitors.data)} />
          </>
        ) : (
          <EmptyState title="Nothing is monitored yet">
            <p className="text-sm text-muted-foreground">Add the first website or API to watch.</p>
            {addButton}
          </EmptyState>
        )
      ) : monitors.isError ? (
        <ErrorState error={monitors.error} onRetry={() => void monitors.refetch()} />
      ) : (
        <Loading />
      )}
      <MonitorFormDialog open={adding} onClose={() => setAdding(false)} />
    </>
  )
}
