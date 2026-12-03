import { useMutation } from '@tanstack/react-query'
import { Link, Outlet, useNavigate } from 'react-router'

import { Button } from '@/components/ui/button'
import { useMe, useResetSession } from '@/features/auth/session'
import { api } from '@/lib/api/client'

/**
 * Root layout: a thin header with the app name. M2 puts the store switcher
 * in the header (store name and color always visible, frontend.md §3).
 */
export function AppLayout() {
  const me = useMe().data
  const navigate = useNavigate()
  const resetSession = useResetSession()
  const logout = useMutation({
    // Whatever the server answers, this device forgets the session.
    mutationFn: () => api.POST('/auth/logout'),
    onSettled: () => {
      resetSession(null)
      void navigate('/login', { replace: true })
    },
  })

  return (
    <div className="bg-background text-foreground flex min-h-dvh flex-col">
      <header className="flex h-14 items-center gap-3 border-b px-4">
        <Link to="/" className="font-semibold">
          FamilyShop Hub
        </Link>
        {/* Store switcher goes here (M2). */}
        {me && (
          <div className="ml-auto flex items-center gap-2">
            <span className="text-muted-foreground hidden text-sm sm:inline">
              {me.user.displayName}
            </span>
            <Button
              variant="ghost"
              className="h-11"
              disabled={logout.isPending}
              onClick={() => {
                logout.mutate()
              }}
            >
              Đăng xuất
            </Button>
          </div>
        )}
      </header>
      <main className="flex-1">
        <Outlet />
      </main>
    </div>
  )
}
