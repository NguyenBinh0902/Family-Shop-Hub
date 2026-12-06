import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, ensureOk, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

const path = { params: { path: { householdId: '' } } }
const membersKey = (householdId: string) => ['households', householdId, 'members'] as const
const invitationsKey = (householdId: string) => ['households', householdId, 'invitations'] as const

function params(householdId: string) {
  return { params: { path: { ...path.params.path, householdId } } }
}

// Other people change these lists (someone accepts a link), so a cached copy
// is never trusted when the page opens.
const fresh = { staleTime: 0, refetchOnMount: 'always' } as const

export function useMembers(householdId: string) {
  return useQuery({
    ...fresh,
    queryKey: membersKey(householdId),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/households/{householdId}/members', { ...params(householdId), signal }),
      ),
  })
}

export function useInvitations(householdId: string) {
  return useQuery({
    ...fresh,
    queryKey: invitationsKey(householdId),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/households/{householdId}/invitations', { ...params(householdId), signal }),
      ),
  })
}

/** Mutations that change who belongs to the household refresh both lists. */
function useHouseholdMutation<T>(householdId: string, fn: (arg: T) => Promise<void>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSettled: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: membersKey(householdId) }),
        queryClient.invalidateQueries({ queryKey: invitationsKey(householdId) }),
        queryClient.invalidateQueries({ queryKey: ['me'] }),
      ])
    },
  })
}

export function useRevokeMembership(householdId: string) {
  return useHouseholdMutation(householdId, async (membershipId: string) => {
    ensureOk(
      await api.DELETE('/households/{householdId}/memberships/{membershipId}', {
        params: { path: { householdId, membershipId } },
      }),
    )
  })
}

export function useRemoveMember(householdId: string) {
  return useHouseholdMutation(householdId, async (userId: string) => {
    ensureOk(
      await api.DELETE('/households/{householdId}/members/{userId}', {
        params: { path: { householdId, userId } },
      }),
    )
  })
}

export function useRevokeInvitation(householdId: string) {
  return useHouseholdMutation(householdId, async (invitationId: string) => {
    ensureOk(
      await api.DELETE('/households/{householdId}/invitations/{invitationId}', {
        params: { path: { householdId, invitationId } },
      }),
    )
  })
}

export function useCreateInvitation(householdId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: components['schemas']['Assignment']) =>
      unwrap(
        await api.POST('/households/{householdId}/invitations', { ...params(householdId), body }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: invitationsKey(householdId) })
    },
  })
}
