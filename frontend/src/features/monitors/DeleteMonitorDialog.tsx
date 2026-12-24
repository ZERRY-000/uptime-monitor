import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'

import { deleteMonitor, isNotFound, MONITORS_KEY } from '@/api'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import type { Monitor } from '@/types'

interface Props {
  monitor: Monitor
  open: boolean
  onClose: () => void
  onDeleted?: () => void
}

export function DeleteMonitorDialog({ monitor, open, onClose, onDeleted }: Props) {
  const queryClient = useQueryClient()
  const remove = useMutation({
    // already gone, for example deleted in another tab, is what was asked for
    mutationFn: () =>
      deleteMonitor(monitor.id).catch((err: unknown) => {
        if (!isNotFound(err)) throw err
      }),
    onSuccess: () => {
      toast.success(`Deleted ${monitor.name}`)
      onClose()
      onDeleted?.()
      void queryClient.invalidateQueries({ queryKey: MONITORS_KEY })
    },
  })

  function onOpenChange(next: boolean) {
    if (next || remove.isPending) return
    remove.reset()
    onClose()
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogTitle className="break-words">Delete {monitor.name}?</DialogTitle>
        <DialogDescription>
          It is no longer checked, and it disappears from here together with its history. There is no undo. To stop the
          checks for a while, pause it instead.
        </DialogDescription>
        {remove.isError && (
          <p role="alert" className="mt-3 text-sm text-down">
            {remove.error.message}
          </p>
        )}
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={remove.isPending}>
            Cancel
          </Button>
          <Button variant="destructive" onClick={() => remove.mutate()} disabled={remove.isPending}>
            {remove.isPending ? 'Deleting…' : 'Delete'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
