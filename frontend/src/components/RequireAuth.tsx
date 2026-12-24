import { useQuery } from '@tanstack/react-query'
import { Navigate, Outlet, useLocation } from 'react-router-dom'

import { getMe, isUnauthorized, ME_KEY } from '@/api'
import { Header } from '@/components/Header'
import { ErrorState, Loading } from '@/components/states'

// The pages behind login. App.tsx refetches this query after a 401 from any other call, so a
// session that runs out while the page is open lands on /login too.
export function RequireAuth() {
  const location = useLocation()
  const me = useQuery({ queryKey: ME_KEY, queryFn: getMe, retry: false, staleTime: Infinity })

  if (me.isError && isUnauthorized(me.error)) {
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />
  }
  if (!me.data) {
    return me.isError ? <ErrorState error={me.error} onRetry={() => void me.refetch()} /> : <Loading />
  }
  return (
    <>
      <Header email={me.data.email} />
      <main className="mx-auto w-full max-w-5xl px-4 py-6">
        <Outlet />
      </main>
    </>
  )
}
