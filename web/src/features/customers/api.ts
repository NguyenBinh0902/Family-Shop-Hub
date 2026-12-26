import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { ApiError, api, unwrap } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'

export type Customer = components['schemas']['Customer']
export type CustomerHit = components['schemas']['CustomerHit']
export type CustomerInput = components['schemas']['CustomerInput']
export type CustomerDetail = components['schemas']['CustomerDetail']
export type CollectionMethod = components['schemas']['CollectionMethod']
export type DebtCollection = components['schemas']['DebtCollection']
export type DebtCollectionInput = components['schemas']['DebtCollectionInput']
type CustomerPage = components['schemas']['CustomerPage']
type OrderPage = components['schemas']['OrderPage']

const path = (storeId: string) => ({ params: { path: { storeId } } })

/**
 * Customers of the whole household by phone prefix or name (UC-22, Q7),
 * with their debt at this store; owing keeps those who owe here.
 */
export function useCustomers(storeId: string, q: string, owing = false) {
  return useInfiniteQuery({
    queryKey: ['stores', storeId, 'customers', 'list', q, owing],
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: CustomerPage) => last.nextCursor,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/customers', {
          params: {
            path: { storeId },
            query: { q: q || undefined, owing: owing || undefined, cursor: pageParam },
          },
          signal,
        }),
      ),
  })
}

/**
 * Adds a customer. A phone the household already has gives that customer
 * back with existing: true rather than a second one (BR-20).
 */
export function useCreateCustomer(storeId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: CustomerInput) =>
      unwrap(await api.POST('/stores/{storeId}/customers', { ...path(storeId), body })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId, 'customers'] }),
  })
}

export function useUpdateCustomer(storeId: string, customerId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: CustomerInput) =>
      unwrap(
        await api.PATCH('/stores/{storeId}/customers/{customerId}', {
          params: { path: { storeId, customerId } },
          body,
        }),
      ),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId, 'customers'] }),
  })
}

/** The customer with what they bought and owe at this store (UC-23, Q8). */
export function useCustomer(storeId: string, customerId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'customers', 'one', customerId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/customers/{customerId}', {
          params: { path: { storeId, customerId } },
          signal,
        }),
      ),
  })
}

export function useCustomerOrders(storeId: string, customerId: string) {
  return useInfiniteQuery({
    queryKey: ['stores', storeId, 'customers', 'orders', customerId],
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: OrderPage) => last.nextCursor,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/customers/{customerId}/orders', {
          params: { path: { storeId, customerId }, query: { cursor: pageParam } },
          signal,
        }),
      ),
  })
}

/** What the customer bought and owes in every store of the household, for owners (BR-21). */
export function useCustomerHousehold(householdId: string, customerId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['households', householdId, 'customers', customerId],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/households/{householdId}/customers/{customerId}/summary', {
          params: { path: { householdId, customerId } },
          signal,
        }),
      ),
  })
}

/** "Khách đang nợ" on the store's home page (Q15). */
export function useDebtSummary(storeId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['stores', storeId, 'customers', 'debt-summary'],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/receivables/summary', { ...path(storeId), signal })),
  })
}

/**
 * Collects a debt (UC-24). Like an order, a send that got no answer is
 * retried with the same id, so the server answers with the receipt it
 * already has instead of collecting twice (BR-17).
 */
export function useCollectDebt(storeId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (body: DebtCollectionInput) =>
      unwrap(await api.POST('/stores/{storeId}/debt-collections', { ...path(storeId), body })),
    retry: (failures, err) => !(err instanceof ApiError) && failures < 3,
    retryDelay: (attempt) => 500 * 2 ** attempt,
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId] }),
  })
}

export function useDebtCollection(storeId: string, collectionId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'debt-collections', collectionId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/debt-collections/{collectionId}', {
          params: { path: { storeId, collectionId } },
          signal,
        }),
      ),
  })
}
