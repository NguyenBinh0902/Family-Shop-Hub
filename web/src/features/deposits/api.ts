import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { ApiError, api, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

export type Deposit = components['schemas']['Deposit']
export type DepositInput = components['schemas']['DepositInput']
export type DepositStatus = components['schemas']['DepositStatus']
export type CancelDepositInput = components['schemas']['CancelDepositInput']
type DepositPage = components['schemas']['DepositPage']

const path = (storeId: string) => ({ params: { path: { storeId } } })
const key = (storeId: string) => ['stores', storeId, 'deposits']

/** The store's deposits of one status, newest first (UC-19). */
export function useDeposits(storeId: string, status: DepositStatus) {
  return useInfiniteQuery({
    queryKey: [...key(storeId), 'list', status],
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: DepositPage) => last.nextCursor,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/deposits', {
          params: { path: { storeId }, query: { status, cursor: pageParam } },
          signal,
        }),
      ),
  })
}

export function useDeposit(storeId: string, depositId: string | undefined) {
  return useQuery({
    queryKey: [...key(storeId), 'one', depositId],
    enabled: !!depositId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/deposits/{depositId}', {
          params: { path: { storeId, depositId: depositId ?? '' } },
          signal,
        }),
      ),
  })
}

/** "Đang giữ cọc" on the store's home page (M6 plan Q2). */
export function useDepositSummary(storeId: string, enabled: boolean) {
  return useQuery({
    queryKey: [...key(storeId), 'summary'],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/deposits/summary', { ...path(storeId), signal })),
  })
}

/**
 * Takes a deposit (UC-19). A send without an answer is retried with the
 * same id, so the server answers with the deposit it has (BR-17).
 */
export function useCreateDeposit(storeId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: DepositInput) =>
      unwrap(await api.POST('/stores/{storeId}/deposits', { ...path(storeId), body })),
    retry: (failures, err) => !(err instanceof ApiError) && failures < 3,
    retryDelay: (attempt) => 500 * 2 ** attempt,
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId] }),
  })
}

export function useCancelDeposit(storeId: string, depositId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: CancelDepositInput) =>
      unwrap(
        await api.POST('/stores/{storeId}/deposits/{depositId}/cancel', {
          params: { path: { storeId, depositId } },
          body,
        }),
      ),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId] }),
  })
}

/** Every unit that held a serial in the household (UC-25, owners). */
export async function lookupHouseholdSerial(householdId: string, serial: string) {
  return unwrap(
    await api.GET('/households/{householdId}/serial-units/lookup', {
      params: { path: { householdId }, query: { serial } },
    }),
  )
}
