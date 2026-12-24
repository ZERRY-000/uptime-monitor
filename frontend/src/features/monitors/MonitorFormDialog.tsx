import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { FormEvent } from 'react'
import { toast } from 'sonner'

import { createMonitor, MONITORS_KEY, monitorKey, updateMonitor } from '@/api'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { fieldOfError } from '@/lib/monitors'
import type { Monitor, MonitorSettings } from '@/types'

// the API's own defaults for a new monitor
const DEFAULTS: MonitorSettings = { name: '', url: '', interval_seconds: 60, timeout_ms: 10_000, expected_status: 200 }

interface Props {
  monitor?: Monitor // none: add a new one
  open: boolean
  onClose: () => void
}

export function MonitorFormDialog({ monitor, open, onClose }: Props) {
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent>
        <DialogTitle>{monitor ? 'Edit monitor' : 'Add monitor'}</DialogTitle>
        <DialogDescription>A GET request goes to the URL on every round.</DialogDescription>
        <MonitorForm monitor={monitor} onDone={onClose} />
      </DialogContent>
    </Dialog>
  )
}

// Its own component, so it starts fresh every time the dialog opens. The inputs keep what is
// typed themselves (defaultValue), so a refresh of the page's data doesn't overwrite it.
function MonitorForm({ monitor, onDone }: { monitor?: Monitor; onDone: () => void }) {
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (input: MonitorSettings) => (monitor ? updateMonitor(monitor.id, input) : createMonitor(input)),
    onSuccess: (saved) => {
      queryClient.setQueryData(monitorKey(saved.id), saved)
      void queryClient.invalidateQueries({ queryKey: MONITORS_KEY })
      toast.success(monitor ? 'Changes saved' : `Added ${saved.name}`)
      onDone()
    },
  })

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    e.stopPropagation()
    const form = new FormData(e.currentTarget)
    save.mutate({
      name: String(form.get('name')),
      url: String(form.get('url')),
      interval_seconds: Number(form.get('interval_seconds')),
      timeout_ms: Number(form.get('timeout_ms')),
      expected_status: Number(form.get('expected_status')),
    })
  }

  // The browser only checks that nothing is empty; the limits are the API's.
  const message = save.error?.message ?? null
  const wrongField = message && fieldOfError(message)
  const field = (name: keyof MonitorSettings) => ({
    name,
    required: true,
    defaultValue: (monitor ?? DEFAULTS)[name],
    error: wrongField === name ? message : null,
  })

  return (
    <form onSubmit={onSubmit} className="mt-4 flex flex-col gap-4">
      <Field label="Name" {...field('name')} autoComplete="off" />
      <Field label="URL" {...field('url')} inputMode="url" autoComplete="off" autoCapitalize="none" spellCheck={false} placeholder="https://example.com" />
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label="Check every (seconds)" {...field('interval_seconds')} type="number" hint="30 to 86400" />
        <Field label="Timeout (ms)" {...field('timeout_ms')} type="number" hint="100 to 30000" />
        <Field label="Expected status" {...field('expected_status')} type="number" hint="Any other status is a failure" />
      </div>
      {message && !wrongField && (
        <p role="alert" className="text-sm text-down">
          {message}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? 'Saving…' : monitor ? 'Save' : 'Add monitor'}
        </Button>
      </div>
    </form>
  )
}
