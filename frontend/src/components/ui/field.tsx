import { useId, type ComponentProps } from 'react'

/** An input with its label, and a hint that an error replaces. */
export function Field({ label, hint, error, ...props }: ComponentProps<'input'> & { label: string; hint?: string; error?: string | null }) {
  const id = useId()
  const note = error || hint
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      {/* 16px text on phones: iOS zooms in on anything smaller */}
      <input
        id={id}
        aria-invalid={Boolean(error)}
        aria-describedby={note ? `${id}-note` : undefined}
        className="h-9 w-full rounded-lg border border-input bg-background px-3 text-base outline-none placeholder:text-muted-foreground focus-visible:ring-3 focus-visible:ring-ring/50 aria-invalid:border-down md:text-sm"
        {...props}
      />
      {note && (
        <p id={`${id}-note`} role={error ? 'alert' : undefined} className={error ? 'text-sm text-down' : 'text-xs text-muted-foreground'}>
          {note}
        </p>
      )}
    </div>
  )
}
