import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { meKey } from '@/features/auth/session'
import { api, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

export type Store = components['schemas']['Store']
export type StoreType = components['schemas']['StoreType']
export type CreateStore = components['schemas']['CreateStore']
export type UpdateStore = components['schemas']['UpdateStore']

export const storeKey = (storeId: string) => ['stores', storeId] as const

export function useStoreTypes() {
  return useQuery({
    queryKey: ['store-types'],
    queryFn: async ({ signal }) => unwrap(await api.GET('/store-types', { signal })),
    staleTime: Infinity,
  })
}

/** The store of the URL. Its capabilities decide what the UI offers. */
export function useStore(storeId: string | undefined) {
  return useQuery({
    queryKey: storeKey(storeId ?? ''),
    enabled: !!storeId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}', {
          params: { path: { storeId: storeId ?? '' } },
          signal,
        }),
      ),
  })
}

/** Store changes also change the switcher, which comes from /me. */
function useStoreChange<T>(fn: (arg: T) => Promise<Store>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: async (store) => {
      queryClient.setQueryData(storeKey(store.id), store)
      await queryClient.invalidateQueries({ queryKey: meKey })
    },
  })
}

export function useCreateStore(householdId: string) {
  return useStoreChange(async (body: CreateStore) =>
    unwrap(
      await api.POST('/households/{householdId}/stores', {
        params: { path: { householdId } },
        body,
      }),
    ),
  )
}

export function useUpdateStore(storeId: string) {
  return useStoreChange(async (body: UpdateStore) =>
    unwrap(await api.PATCH('/stores/{storeId}', { params: { path: { storeId } }, body })),
  )
}

export function useStoreStatus(storeId: string) {
  const params = { params: { path: { storeId } } }
  return {
    suspend: useStoreChange(async () =>
      unwrap(await api.POST('/stores/{storeId}/suspend', params)),
    ),
    resume: useStoreChange(async () => unwrap(await api.POST('/stores/{storeId}/resume', params))),
    close: useStoreChange(async (confirmName: string) =>
      unwrap(await api.POST('/stores/{storeId}/close', { ...params, body: { confirmName } })),
    ),
  }
}
