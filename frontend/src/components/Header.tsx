import { Activity, LogOut } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'

import { logout } from '@/api'
import { Button } from '@/components/ui/button'

export function Header({ email }: { email: string }) {
  const [pending, setPending] = useState(false)

  async function onLogout() {
    setPending(true)
    try {
      await logout()
      window.location.assign('/login') // a full page load, so nothing stays in memory
    } catch (err) {
      toast.error(`Could not log out: ${(err as Error).message}`)
      setPending(false)
    }
  }

  return (
    <header className="border-b bg-card">
      <div className="mx-auto flex h-14 max-w-5xl items-center gap-3 px-4">
        <Link to="/" className="flex items-center gap-2 rounded-md font-semibold outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
          <Activity className="size-5 text-up" aria-hidden />
          Uptime Monitor
        </Link>
        <span className="ml-auto hidden truncate text-sm text-muted-foreground sm:block">{email}</span>
        <Button variant="ghost" onClick={onLogout} disabled={pending} className="ml-auto sm:ml-0">
          <LogOut aria-hidden />
          Log out
        </Button>
      </div>
    </header>
  )
}
