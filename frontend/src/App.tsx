import { MutationCache, QueryCache, QueryClient, QueryClientProvider, type QueryKey } from '@tanstack/react-query'
import { createBrowserRouter, Navigate, RouterProvider } from 'react-router-dom'
import { Toaster } from 'sonner'

import { ApiError, isUnauthorized, ME_KEY } from '@/api'
import { RequireAuth } from '@/components/RequireAuth'
import { DashboardPage } from '@/pages/DashboardPage'
import { LoginPage } from '@/pages/LoginPage'
import { MonitorPage } from '@/pages/MonitorPage'

// A 401 from any call means the session is over: ask /auth/me again, so RequireAuth sees the
// 401 and goes to /login. Login itself is not a query or mutation, so a wrong password
// doesn't end up here.
function onUnauthorized(err: unknown, key?: QueryKey) {
  if (isUnauthorized(err) && key?.[0] !== ME_KEY[0]) void queryClient.invalidateQueries({ queryKey: ME_KEY })
}

const queryClient: QueryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // a 4xx won't change on retry; the pages poll, so one more try is enough for the rest
      retry: (count, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && count < 1,
      networkMode: 'always', // the API may be on this machine, so being offline doesn't matter
    },
    mutations: { networkMode: 'always' },
  },
  queryCache: new QueryCache({ onError: (err, query) => onUnauthorized(err, query.queryKey) }),
  mutationCache: new MutationCache({ onError: (err) => onUnauthorized(err) }),
})

const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  {
    element: <RequireAuth />,
    children: [
      { path: '/', element: <DashboardPage /> },
      { path: '/monitors/:id', element: <MonitorPage /> },
    ],
  },
  { path: '*', element: <Navigate to="/" replace /> },
])

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <Toaster theme="system" position="bottom-right" />
    </QueryClientProvider>
  )
}
