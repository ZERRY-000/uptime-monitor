import { StateIcon } from '@/features/monitors/StateBadge'
import { countStates, STATE_LABEL } from '@/lib/monitors'
import { cn } from '@/lib/utils'
import type { Monitor, State } from '@/types'

const ORDER: State[] = ['up', 'down', 'paused', 'no_data']

export function SummaryBar({ monitors }: { monitors: Monitor[] }) {
  const counts = countStates(monitors)
  return (
    <dl className="mb-6 grid grid-cols-2 gap-3 sm:grid-cols-4">
      {ORDER.map((state) => (
        <div
          key={state}
          className={cn('rounded-xl border bg-card px-4 py-3', state === 'down' && counts.down > 0 && 'border-down/60 bg-down/10')}
        >
          <dt className="flex items-center gap-1.5 text-sm text-muted-foreground">
            <StateIcon state={state} className="size-4" />
            {STATE_LABEL[state]}
          </dt>
          <dd className="mt-1 text-3xl font-semibold">{counts[state]}</dd>
        </div>
      ))}
    </dl>
  )
}
