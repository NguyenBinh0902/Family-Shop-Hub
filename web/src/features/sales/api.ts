import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { ApiError, api, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

export type PosCatalog = components['schemas']['PosCatalog']
export type PosProduct = components['schemas']['PosProduct']
export type PosOptionGroup = components['schemas']['PosOptionGroup']
export type PosAccount = components['schemas']['PosAccount']
export type Order = components['schemas']['Order']
export type OrderInput = components['schemas']['OrderInput']
export type OrderStatus = components['schemas']['OrderStatus']
export type OrderSummary = components['schemas']['OrderSummary']
export type SalePaymentMethod = components['schemas']['SalePaymentMethod']
export type DiscountType = components['schemas']['DiscountType']
export type SalesToday = components['schemas']['SalesToday']
type OrderPage = components['schemas']['OrderPage']

const path = (storeId: string) => ({ params: { path: { storeId } } })

/** Everything the till shows, loaded at once (Q17). */
export function usePosCatalog(storeId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'pos', 'catalog'],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/pos/catalog', { ...path(storeId), signal })),
  })
}

/**
 * Sends an order. A failure without an answer from the server (the network
 * dropped) is retried with the same body and so the same id: the server
 * returns the order it already has instead of selling twice (BR-17). An
 * answer from the server is never retried.
 */
export function useCreateOrder(storeId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: OrderInput) =>
      unwrap(await api.POST('/stores/{storeId}/orders', { ...path(storeId), body })),
    retry: (failures, err) => !(err instanceof ApiError) && failures < 3,
    retryDelay: (attempt) => 500 * 2 ** attempt,
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId] }),
  })
}

export function useCancelOrder(storeId: string, orderId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (reason: string) =>
      unwrap(
        await api.POST('/stores/{storeId}/orders/{orderId}/cancel', {
          params: { path: { storeId, orderId } },
          body: { reason },
        }),
      ),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId] }),
  })
}

/** One business day's orders, newest first, one page more on "Xem thêm" (Q16). */
export function useOrders(storeId: string, date: string, status?: OrderStatus) {
  return useInfiniteQuery({
    queryKey: ['stores', storeId, 'orders', date, status],
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: OrderPage) => last.nextCursor,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/orders', {
          params: { path: { storeId }, query: { date, status, cursor: pageParam } },
          signal,
        }),
      ),
  })
}

export function useOrder(storeId: string, orderId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'orders', 'one', orderId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/orders/{orderId}', {
          params: { path: { storeId, orderId } },
          signal,
        }),
      ),
  })
}

export function useSalesToday(storeId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['stores', storeId, 'sales', 'today'],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/sales/today', { ...path(storeId), signal })),
  })
}
