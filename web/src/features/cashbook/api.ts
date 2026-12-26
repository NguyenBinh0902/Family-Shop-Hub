import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { ApiError, api, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

export type CashEntry = components['schemas']['CashEntry']
export type CashCategory = components['schemas']['CashCategory']
export type CashDirection = components['schemas']['CashDirection']
export type CashEntryInput = components['schemas']['CashEntryInput']
type CashBook = components['schemas']['CashBook']

const key = (storeId: string) => ['stores', storeId, 'cash-entries']

/**
 * The cash book for a range of days and a category, newest first, with the
 * range's income and expense totals (Q12). Without dates the server takes
 * this month.
 */
export function useCashBook(storeId: string, from?: string, to?: string, category?: CashCategory) {
  return useInfiniteQuery({
    queryKey: [...key(storeId), 'book', from, to, category],
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: CashBook) => last.nextCursor,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/cash-entries', {
          params: { path: { storeId }, query: { from, to, category, cursor: pageParam } },
          signal,
        }),
      ),
  })
}

/** Retries only sends that got no answer, with the same id (BR-17). */
const retry = (failures: number, err: unknown) => !(err instanceof ApiError) && failures < 3
const retryDelay = (attempt: number) => 500 * 2 ** attempt

export function useCreateCashEntry(storeId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: CashEntryInput) =>
      unwrap(
        await api.POST('/stores/{storeId}/cash-entries', { params: { path: { storeId } }, body }),
      ),
    retry,
    retryDelay,
    onSettled: () => queryClient.invalidateQueries({ queryKey: key(storeId) }),
  })
}

/** An entry with its adjustments and their total (UC-26). */
export function useCashEntry(storeId: string, entryId: string) {
  return useQuery({
    queryKey: [...key(storeId), 'one', entryId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/cash-entries/{entryId}', {
          params: { path: { storeId, entryId } },
          signal,
        }),
      ),
  })
}

/** Adds an adjustment; the entry itself never changes (BR-23, Q4). */
export function useAdjustCashEntry(storeId: string, entryId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: { id: string; amount: number; reason: string }) =>
      unwrap(
        await api.POST('/stores/{storeId}/cash-entries/{entryId}/adjustments', {
          params: { path: { storeId, entryId } },
          body,
        }),
      ),
    retry,
    retryDelay,
    onSettled: () => queryClient.invalidateQueries({ queryKey: key(storeId) }),
  })
}
