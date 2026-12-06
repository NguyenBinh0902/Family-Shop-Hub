import { useQuery, useQueryClient } from '@tanstack/react-query'

import { api, isUnauthenticated, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'
import { lastStore } from '@/lib/stores'

export type Me = components['schemas']['Me']

export const meKey = ['me'] as const

/**
 * The logged-in user, or null when not logged in. It is the single source of
 * truth about the session: the cookie itself is invisible to JavaScript.
 */
export function useMe() {
  return useQuery({
    queryKey: meKey,
    queryFn: async ({ signal }): Promise<Me | null> => {
      try {
        return unwrap(await api.GET('/me', { signal }))
      } catch (err) {
        if (isUnauthenticated(err)) return null
        throw err
      }
    },
    staleTime: 60_000,
    retry: false,
  })
}

export type MyStore = components['schemas']['MyStore']
export type MyHousehold = components['schemas']['MyHousehold']

/** Every store the user may enter, across households. */
export function allStores(me: Me): (MyStore & { householdId: string })[] {
  return me.households.flatMap((h) => h.stores.map((s) => ({ ...s, householdId: h.id })))
}

/**
 * Where to go after logging in or opening the app (UC-02, UC-07): the store
 * chosen last on this browser if still reachable; otherwise the only store
 * for someone working in one store; an owner's household; else the household
 * list. Only registering leads into the store wizard (RegisterPage).
 */
export function homePath(me: Me): string {
  const stores = allStores(me)
  const last = lastStore.get(me.user.id)
  if (last && stores.some((s) => s.id === last)) return `/stores/${last}`

  const owned = me.households.filter((h) => h.memberships.some((m) => m.role === 'OWNER'))
  if (owned.length === 0 && stores.length === 1) return `/stores/${stores[0].id}`
  if (me.households.length === 1 && owned.length === 1) return `/households/${owned[0].id}/overview`
  return '/households'
}

/** The household a store belongs to, if the user may enter it. */
export function householdOfStore(me: Me, storeId: string): MyHousehold | undefined {
  return me.households.find((h) => h.stores.some((s) => s.id === storeId))
}

export function isOwnerOf(me: Me, householdId: string): boolean {
  return me.households.some(
    (h) => h.id === householdId && h.memberships.some((m) => m.role === 'OWNER'),
  )
}

/** Forgets everything cached for the previous user. */
export function useResetSession() {
  const queryClient = useQueryClient()
  return (me: Me | null) => {
    queryClient.clear()
    queryClient.setQueryData(meKey, me)
  }
}

export function useAuthConfig() {
  return useQuery({
    queryKey: ['auth-config'],
    queryFn: async ({ signal }) => unwrap(await api.GET('/auth/config', { signal })),
    staleTime: Infinity,
  })
}

const invitationKey = 'familyshop.invitation'

/**
 * Keeps an invitation code while its holder logs in or registers. Session
 * storage dies with the tab, and the code never goes to the server in a URL.
 */
export const pendingInvitation = {
  get: () => sessionStorage.getItem(invitationKey),
  set: (code: string) => {
    sessionStorage.setItem(invitationKey, code)
  },
  clear: () => {
    sessionStorage.removeItem(invitationKey)
  },
}
