import { useQueryClient } from '@tanstack/react-query'
import { Activity } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'

import { ApiError, login } from '@/api'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { useNow } from '@/hooks/useNow'
import { formatDuration } from '@/lib/format'

export function LoginPage() {
  const navigate = useNavigate()
  const from = (useLocation().state as { from?: string } | null)?.from ?? '/'
  const queryClient = useQueryClient()
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [blockedUntil, setBlockedUntil] = useState(0) // after a 429
  const wait = Math.ceil((blockedUntil - useNow()) / 1000)

  // Not a useMutation on purpose: App.tsx reads a mutation's 401 as "the session is over",
  // but here it means a wrong password.
  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    setPending(true)
    setError(null)
    try {
      await login({ email: String(form.get('email')), password: String(form.get('password')) })
      queryClient.clear() // forget the 401 that led here
      navigate(from, { replace: true })
    } catch (err) {
      if (err instanceof ApiError && err.retryAfter) setBlockedUntil(Date.now() + err.retryAfter * 1000)
      else setError((err as Error).message)
      setPending(false)
    }
  }

  return (
    <main className="flex min-h-svh items-center justify-center p-4">
      <form onSubmit={onSubmit} className="flex w-full max-w-sm flex-col gap-4 rounded-xl border bg-card p-6">
        <h1 className="flex items-center gap-2 text-xl font-semibold">
          <Activity className="size-6 text-up" aria-hidden />
          Uptime Monitor
        </h1>
        <Field label="Email" type="email" name="email" autoComplete="username" required autoFocus />
        <Field label="Password" type="password" name="password" autoComplete="current-password" required />
        {wait > 0 ? (
          <p className="text-sm text-down">
            <span role="alert">Too many login attempts.</span> Try again in {formatDuration(wait)}.
          </p>
        ) : (
          error && (
            <p role="alert" className="text-sm text-down">
              {error}
            </p>
          )
        )}
        <Button type="submit" disabled={pending || wait > 0}>
          {pending ? 'Logging in…' : 'Log in'}
        </Button>
      </form>
    </main>
  )
}
