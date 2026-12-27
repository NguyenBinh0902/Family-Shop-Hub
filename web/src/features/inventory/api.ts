import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

export type StockItem = components['schemas']['StockItem']
export type Supplier = components['schemas']['Supplier']
export type PaymentAccount = components['schemas']['PaymentAccount']
export type PaymentMethod = components['schemas']['PaymentMethod']
export type PurchaseReceiptInput = components['schemas']['PurchaseReceiptInput']
export type PurchaseReceipt = components['schemas']['PurchaseReceipt']
export type StockCountInput = components['schemas']['StockCountInput']
export type StockCount = components['schemas']['StockCount']
type ReceiptPage = components['schemas']['PurchaseReceiptPage']
type CountPage = components['schemas']['StockCountPage']

const path = (storeId: string) => ({ params: { path: { storeId } } })

export function useStock(storeId: string, filter: 'all' | 'low', enabled = true) {
  return useQuery({
    queryKey: ['stores', storeId, 'stock', filter],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/stock', {
          params: { path: { storeId }, query: { filter } },
          signal,
        }),
      ),
  })
}

export function useStockSummary(storeId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['stores', storeId, 'stock', 'summary'],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/stock/summary', { ...path(storeId), signal })),
  })
}

export function useSuppliers(storeId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'suppliers'],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/suppliers', { ...path(storeId), signal })),
  })
}

export function usePaymentAccounts(storeId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'payment-accounts'],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/payment-accounts', { ...path(storeId), signal })),
  })
}

function useInventoryChange<A, R>(storeId: string, fn: (arg: A) => Promise<R>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId] }),
  })
}

export function useCreateSupplier(storeId: string) {
  return useInventoryChange(storeId, async (body: { name: string; phone?: string }) =>
    unwrap(await api.POST('/stores/{storeId}/suppliers', { ...path(storeId), body })),
  )
}

/**
 * Records a receipt. The form keeps one id per attempt, so a retry after a
 * lost response returns the receipt already recorded (Q7).
 */
export function useCreateReceipt(storeId: string) {
  return useInventoryChange(storeId, async (body: PurchaseReceiptInput) =>
    unwrap(await api.POST('/stores/{storeId}/purchase-receipts', { ...path(storeId), body })),
  )
}

export function useCreateCount(storeId: string) {
  return useInventoryChange(storeId, async (body: StockCountInput) =>
    unwrap(await api.POST('/stores/{storeId}/stock-counts', { ...path(storeId), body })),
  )
}

/** A history list, newest first, one page more each time "Xem thêm" is pressed. */
export function useReceipts(storeId: string) {
  return useInfiniteQuery({
    queryKey: ['stores', storeId, 'purchase-receipts'],
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: ReceiptPage) => last.nextCursor,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/purchase-receipts', {
          params: { path: { storeId }, query: { cursor: pageParam } },
          signal,
        }),
      ),
  })
}

export function useCounts(storeId: string) {
  return useInfiniteQuery({
    queryKey: ['stores', storeId, 'stock-counts'],
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: CountPage) => last.nextCursor,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/stock-counts', {
          params: { path: { storeId }, query: { cursor: pageParam } },
          signal,
        }),
      ),
  })
}

export function useReceipt(storeId: string, receiptId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'purchase-receipts', receiptId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/purchase-receipts/{receiptId}', {
          params: { path: { storeId, receiptId } },
          signal,
        }),
      ),
  })
}

export function useCount(storeId: string, countId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'stock-counts', countId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/stock-counts/{countId}', {
          params: { path: { storeId, countId } },
          signal,
        }),
      ),
  })
}

export type SerialCheck = components['schemas']['SerialCheck']
export type SerialUnit = components['schemas']['SerialUnit']
export type SerialStatus = components['schemas']['SerialStatus']
export type WarrantyLookup = components['schemas']['WarrantyLookup']

/** Checks typed serials before the receipt is sent (UC-13, M6 plan Q7). */
export function useCheckSerials(storeId: string) {
  return useMutation({
    mutationFn: async (serials: string[]) =>
      unwrap(
        await api.POST('/stores/{storeId}/serial-units/check', {
          ...path(storeId),
          body: { serials },
        }),
      ),
  })
}

/** The units of a serial product, by serial (UC-18): the till asks for IN_STOCK. */
export function useProductUnits(
  storeId: string,
  productId: string | undefined,
  status?: SerialStatus,
) {
  return useQuery({
    queryKey: ['stores', storeId, 'serial-units', productId, status],
    enabled: !!productId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/products/{productId}/serial-units', {
          params: { path: { storeId, productId: productId ?? '' }, query: { status } },
          signal,
        }),
      ),
  })
}

/** Every unit that held a serial at this store (UC-25), newest first. */
export async function lookupSerial(storeId: string, serial: string): Promise<WarrantyLookup[]> {
  return unwrap(
    await api.GET('/stores/{storeId}/serial-units/lookup', {
      params: { path: { storeId }, query: { serial } },
    }),
  )
}
