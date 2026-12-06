import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, ensureOk, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

export type BusinessEntity = components['schemas']['BusinessEntity']
export type EntityInfo = components['schemas']['EntityInfo']

const entitiesKey = (householdId: string) => ['households', householdId, 'entities'] as const

export function useEntities(householdId: string) {
  return useQuery({
    queryKey: entitiesKey(householdId),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/households/{householdId}/business-entities', {
          params: { path: { householdId } },
          signal,
        }),
      ),
  })
}

/** Every entity change refreshes the list, which carries accounts and wallets. */
function useEntityChange<T, R>(householdId: string, fn: (arg: T) => Promise<R>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: entitiesKey(householdId) })
    },
  })
}

export function useCreateEntity(householdId: string) {
  return useEntityChange(householdId, async (body: EntityInfo) =>
    unwrap(
      await api.POST('/households/{householdId}/business-entities', {
        params: { path: { householdId } },
        body,
      }),
    ),
  )
}

export function useEntityActions(householdId: string, entityId: string) {
  const path = { householdId, entityId }
  return {
    update: useEntityChange(householdId, async (body: EntityInfo) =>
      unwrap(
        await api.PUT('/households/{householdId}/business-entities/{entityId}', {
          params: { path },
          body,
        }),
      ),
    ),
    remove: useEntityChange(householdId, async () => {
      ensureOk(
        await api.DELETE('/households/{householdId}/business-entities/{entityId}', {
          params: { path },
        }),
      )
    }),
    addAccount: useEntityChange(
      householdId,
      async (body: components['schemas']['BankAccountInfo']) =>
        unwrap(
          await api.POST('/households/{householdId}/business-entities/{entityId}/bank-accounts', {
            params: { path },
            body,
          }),
        ),
    ),
    deactivateAccount: useEntityChange(householdId, async (accountId: string) =>
      unwrap(
        await api.DELETE(
          '/households/{householdId}/business-entities/{entityId}/bank-accounts/{accountId}',
          {
            params: { path: { ...path, accountId } },
          },
        ),
      ),
    ),
    addWallet: useEntityChange(householdId, async (body: components['schemas']['WalletInfo']) =>
      unwrap(
        await api.POST('/households/{householdId}/business-entities/{entityId}/wallets', {
          params: { path },
          body,
        }),
      ),
    ),
    deactivateWallet: useEntityChange(householdId, async (walletId: string) =>
      unwrap(
        await api.DELETE(
          '/households/{householdId}/business-entities/{entityId}/wallets/{walletId}',
          {
            params: { path: { ...path, walletId } },
          },
        ),
      ),
    ),
  }
}
