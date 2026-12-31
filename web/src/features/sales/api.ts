import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { ApiError, api, ensureOk, unwrap } from '@/lib/api/client'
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

export type DiningTable = components['schemas']['DiningTable']
export type OpenOrder = components['schemas']['OpenOrder']
export type OpenOrderSummary = components['schemas']['OpenOrderSummary']
export type OpenOrderLineInput = components['schemas']['OpenOrderLineInput']
export type OpenOrderComplete = components['schemas']['OpenOrderComplete']

/**
 * The tables and what is open at each (UC-17). Another phone may open or
 * pay a table at any time, so the list refreshes every 15 seconds.
 */
export function useTables(storeId: string, includeArchived = false) {
  return useQuery({
    queryKey: ['stores', storeId, 'tables', includeArchived],
    refetchInterval: includeArchived ? false : 15_000,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/tables', {
          params: { path: { storeId }, query: { includeArchived } },
          signal,
        }),
      ),
  })
}

function useTableChange<T, R>(storeId: string, fn: (arg: T) => Promise<R>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId, 'tables'] }),
  })
}

export function useCreateTable(storeId: string) {
  return useTableChange(storeId, async (name: string) =>
    unwrap(await api.POST('/stores/{storeId}/tables', { ...path(storeId), body: { name } })),
  )
}

export function useUpdateTable(storeId: string) {
  return useTableChange(
    storeId,
    async (arg: { tableId: string; patch: components['schemas']['TablePatch'] }) =>
      unwrap(
        await api.PATCH('/stores/{storeId}/tables/{tableId}', {
          params: { path: { storeId, tableId: arg.tableId } },
          body: arg.patch,
        }),
      ),
  )
}

/** Every open order; those without a table wait for payment (M7 Q4). */
export function useOpenOrders(storeId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'open-orders'],
    refetchInterval: 15_000,
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/open-orders', { ...path(storeId), signal })),
  })
}

export function useOpenOrder(storeId: string, orderId: string | undefined) {
  return useQuery({
    queryKey: ['stores', storeId, 'open-orders', 'one', orderId],
    enabled: !!orderId,
    // Gone (paid or deleted on another phone) stays gone: no retries.
    retry: (failures, err) => !(err instanceof ApiError) && failures < 3,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/open-orders/{orderId}', {
          params: { path: { storeId, orderId: orderId ?? '' } },
          signal,
        }),
      ),
  })
}

const orderPath = (storeId: string, orderId: string) => ({ params: { path: { storeId, orderId } } })

/**
 * The changes to an open order. Each refreshes the tables, the open orders
 * and this order; none is retried, since each carries the version it read
 * and a resend would only meet VERSION_CONFLICT (BR-35, M7 Q11). Creating
 * and paying are idempotent by id instead and are retried like a sale.
 */
export function useOpenOrderActions(storeId: string) {
  const queryClient = useQueryClient()
  const settle = () => {
    void queryClient.invalidateQueries({ queryKey: ['stores', storeId, 'tables'] })
    void queryClient.invalidateQueries({ queryKey: ['stores', storeId, 'open-orders'] })
  }
  const retry = (failures: number, err: unknown) => !(err instanceof ApiError) && failures < 3
  return {
    create: useMutation({
      mutationFn: async (body: components['schemas']['OpenOrderCreate']) =>
        unwrap(await api.POST('/stores/{storeId}/open-orders', { ...path(storeId), body })),
      retry,
      onSettled: settle,
    }),
    update: useMutation({
      mutationFn: async (arg: {
        orderId: string
        body: components['schemas']['OpenOrderUpdate']
      }) =>
        unwrap(
          await api.PUT('/stores/{storeId}/open-orders/{orderId}', {
            ...orderPath(storeId, arg.orderId),
            body: arg.body,
          }),
        ),
      onSettled: settle,
    }),
    move: useMutation({
      mutationFn: async (arg: { orderId: string; version: number; tableId: string }) =>
        unwrap(
          await api.POST('/stores/{storeId}/open-orders/{orderId}/move', {
            ...orderPath(storeId, arg.orderId),
            body: { version: arg.version, tableId: arg.tableId },
          }),
        ),
      onSettled: settle,
    }),
    merge: useMutation({
      mutationFn: async (arg: {
        orderId: string
        version: number
        sourceOrderId: string
        sourceVersion: number
      }) =>
        unwrap(
          await api.POST('/stores/{storeId}/open-orders/{orderId}/merge', {
            ...orderPath(storeId, arg.orderId),
            body: {
              version: arg.version,
              sourceOrderId: arg.sourceOrderId,
              sourceVersion: arg.sourceVersion,
            },
          }),
        ),
      onSettled: settle,
    }),
    split: useMutation({
      mutationFn: async (arg: { orderId: string; body: components['schemas']['OpenOrderSplit'] }) =>
        unwrap(
          await api.POST('/stores/{storeId}/open-orders/{orderId}/split', {
            ...orderPath(storeId, arg.orderId),
            body: arg.body,
          }),
        ),
      onSettled: settle,
    }),
    remove: useMutation({
      mutationFn: async (arg: { orderId: string; version: number }) => {
        ensureOk(
          await api.DELETE('/stores/{storeId}/open-orders/{orderId}', {
            params: { path: { storeId, orderId: arg.orderId }, query: { version: arg.version } },
          }),
        )
      },
      onSettled: settle,
    }),
    complete: useMutation({
      mutationFn: async (arg: { orderId: string; body: OpenOrderComplete }) =>
        unwrap(
          await api.POST('/stores/{storeId}/open-orders/{orderId}/complete', {
            ...orderPath(storeId, arg.orderId),
            body: arg.body,
          }),
        ),
      retry,
      retryDelay: (attempt) => 500 * 2 ** attempt,
      // A sale changes stock, today's figures and the orders too. Not
      // awaited: the paid order is shown at once, the rest catches up.
      onSettled: () => {
        void queryClient.invalidateQueries({ queryKey: ['stores', storeId] })
      },
    }),
  }
}
