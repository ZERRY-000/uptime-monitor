import { CircleCheck, CircleDashed, CirclePause, CircleX, type LucideIcon } from 'lucide-react'

import { useNow } from '@/hooks/useNow'
import { formatSpan } from '@/lib/format'
import { STATE_LABEL } from '@/lib/monitors'
import { cn } from '@/lib/utils'
import type { Monitor, State } from '@/types'

// Each state has its own icon and word, so none depends on colour alone.
const LOOK: Record<State, { icon: LucideIcon; className: string }> = {
  up: { icon: CircleCheck, className: 'text-up' },
  down: { icon: CircleX, className: 'text-down' },
  paused: { icon: CirclePause, className: 'text-muted-foreground' },
  no_data: { icon: CircleDashed, className: 'text-muted-foreground' },
}

export function StateIcon({ state, className }: { state: State; className?: string }) {
  const { icon: Icon, className: color } = LOOK[state]
  return <Icon className={cn('size-5 shrink-0', color, className)} aria-hidden />
}

export function StateBadge({ state }: { state: State }) {
  return (
    <span className={cn('inline-flex items-center gap-1.5 font-medium whitespace-nowrap', LOOK[state].className)}>
      <StateIcon state={state} />
      {STATE_LABEL[state]}
    </span>
  )
}

/** For a monitor with an open incident. A paused one keeps it, but how long is unknown. */
export function DownNote({ monitor, since }: { monitor: Monitor; since: string }) {
  const span = formatSpan(since, null, useNow())
  return monitor.state === 'down' ? `for ${span}` : 'down when paused'
}
