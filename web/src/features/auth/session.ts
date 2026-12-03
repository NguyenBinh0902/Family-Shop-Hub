import { useQuery, useQueryClient } from '@tanstack/react-query'

import { api, isUnauthenticated, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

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

/** Where to go after logging in (UC-02). Store screens come with M2. */
export function homePath(me: Me): string {
  const only = me.households.length === 1 ? me.households[0] : undefined
  if (only?.memberships.some((m) => m.role === 'OWNER')) {
    return `/households/${only.id}/overview`
  }
  return '/households'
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
