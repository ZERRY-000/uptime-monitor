/**
 * Refreshes a query every 5 seconds. TanStack Query stops while the tab is hidden and
 * refetches when it is shown again. Real-time updates (SSE) are planned for v2.
 */
export const POLL = { refetchInterval: 5_000 }
