import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider } from 'react-router/dom'

import { router } from '@/app/router'
import { meKey } from '@/features/auth/session'
import { isUnauthenticated } from '@/lib/api/client'

import './index.css'

// A 401 anywhere means the session ended (logout elsewhere, expiry, password
// reset): drop everything cached for that user, and RequireAuth then sends
// them to the login page.
function onError(err: unknown) {
  if (isUnauthenticated(err)) {
    queryClient.clear()
    queryClient.setQueryData(meKey, null)
  }
}

// Server data lives in TanStack Query's cache, never in global state.
const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({ onError }),
  defaultOptions: {
    queries: { staleTime: 30_000, refetchOnWindowFocus: true },
  },
})

const root = document.getElementById('root')
if (!root) throw new Error('missing #root element')

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
)
