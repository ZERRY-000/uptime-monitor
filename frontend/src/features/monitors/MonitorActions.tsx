import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Pause, Pencil, Play, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { MONITORS_KEY, monitorKey, setMonitorPaused } from '@/api'
import { Button } from '@/components/ui/button'
import { DeleteMonitorDialog } from '@/features/monitors/DeleteMonitorDialog'
import { MonitorFormDialog } from '@/features/monitors/MonitorFormDialog'
import type { Monitor } from '@/types'

/** Pause or resume, edit, delete. `onDeleted` runs after a delete. */
export function MonitorActions({ monitor, onDeleted }: { monitor: Monitor; onDeleted?: () => void }) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState<'edit' | 'delete' | null>(null)
  const close = () => setOpen(null)

  const paused = monitor.state === 'paused'
  const toggle = useMutation({
    mutationFn: () => setMonitorPaused(monitor.id, !paused),
    onSuccess: (updated) => {
      queryClient.setQueryData(monitorKey(monitor.id), updated)
      return queryClient.invalidateQueries({ queryKey: MONITORS_KEY })
    },
    onError: (err) => toast.error(`Could not ${paused ? 'resume' : 'pause'} ${monitor.name}: ${err.message}`),
  })

  const toggleLabel = paused ? 'Resume' : 'Pause'
  return (
    <>
      <Button variant="ghost" size="icon" title={toggleLabel} aria-label={`${toggleLabel} ${monitor.name}`} disabled={toggle.isPending} onClick={() => toggle.mutate()}>
        {paused ? <Play /> : <Pause />}
      </Button>
      <Button variant="ghost" size="icon" title="Edit" aria-label={`Edit ${monitor.name}`} onClick={() => setOpen('edit')}>
        <Pencil />
      </Button>
      <Button variant="ghost" size="icon" title="Delete" aria-label={`Delete ${monitor.name}`} onClick={() => setOpen('delete')}>
        <Trash2 />
      </Button>
      <MonitorFormDialog monitor={monitor} open={open === 'edit'} onClose={close} />
      <DeleteMonitorDialog monitor={monitor} open={open === 'delete'} onClose={close} onDeleted={onDeleted} />
    </>
  )
}
