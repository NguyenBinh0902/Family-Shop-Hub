import { useMutation } from '@tanstack/react-query'
import { Link, Outlet, useNavigate, useParams } from 'react-router'

import { householdOfStore, useMe, useResetSession } from '@/features/auth/session'
import { useStore } from '@/features/stores/api'
import { api } from '@/lib/api/client'

import { AppMenu } from './AppMenu'
import { StoreSwitcher } from './StoreSwitcher'
import { StoreTabs } from './StoreTabs'

/**
 * Root layout. The context comes from the URL only (frontend.md §3): a
 * /stores/:storeId page shows that store's name and colour in the header, a
 * /households/:householdId page that household.
 */
export function AppLayout() {
  const me = useMe().data
  const { storeId, householdId: householdParam } = useParams()
  const store = useStore(me ? storeId : undefined).data
  const householdId =
    householdParam ??
    store?.householdId ??
    (me && storeId ? householdOfStore(me, storeId)?.id : undefined)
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
      <header className="flex h-14 items-center gap-2 border-b px-3">
        {me ? (
          <>
            <div className="min-w-0 flex-1">
              <StoreSwitcher
                me={me}
                householdId={householdId}
                current={store ? { id: store.id, name: store.name, color: store.color } : undefined}
              />
            </div>
            <AppMenu
              me={me}
              householdId={householdId}
              storeId={storeId}
              onLogout={() => {
                logout.mutate()
              }}
            />
          </>
        ) : (
          <Link to="/" className="font-semibold">
            FamilyShop Hub
          </Link>
        )}
      </header>
      {/* Room for the tab bar, so it never covers the end of a page. */}
      <main className={store ? 'flex-1 pb-20' : 'flex-1'}>
        <Outlet />
      </main>
      {me && store && <StoreTabs store={store} />}
    </div>
  )
}
