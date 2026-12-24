import { Loader2, TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'

import { Button } from '@/components/ui/button'
import { useNow } from '@/hooks/useNow'
import { formatAgo, formatDateTime } from '@/lib/format'

export function Loading() {
  return (
    <div role="status" className="flex justify-center py-16 text-muted-foreground">
      <Loader2 className="size-6 animate-spin" aria-hidden />
      <span className="sr-only">Loading</span>
    </div>
  )
}

export function EmptyState({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-xl border border-dashed px-4 py-12 text-center">
      <p className="font-medium">{title}</p>
      {children}
    </div>
  )
}

/** Nothing to show: the first load failed. */
export function ErrorState({ error, onRetry }: { error: Error; onRetry: () => void }) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3 px-4 py-12 text-center">
      <TriangleAlert className="size-6 text-down" aria-hidden />
      <p>{error.message}</p>
      <Button variant="outline" onClick={onRetry}>
        Try again
      </Button>
    </div>
  )
}

/** A refresh failed, so what is on the page is old. */
export function StaleNotice({ error, since }: { error: Error; since: number }) {
  return (
    <div className="mb-4 flex items-start gap-2 rounded-lg border border-warn/50 bg-warn/10 px-3 py-2 text-sm">
      <TriangleAlert className="mt-0.5 size-4 shrink-0 text-warn" aria-hidden />
      <p>
        {/* only this part is announced; the age changes every second */}
        <span role="status">{error.message}.</span> Showing data from <TimeAgo time={new Date(since).toISOString()} />.
        Still trying.
      </p>
    </div>
  )
}

export function TimeAgo({ time }: { time: string }) {
  const now = useNow()
  return (
    <time dateTime={time} title={formatDateTime(time)}>
      {formatAgo(time, now)}
    </time>
  )
}
