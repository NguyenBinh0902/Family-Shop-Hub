import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, unwrap } from '@/lib/api/client'
import type { components, operations } from '@/lib/api/schema'

export type Product = components['schemas']['Product']
export type ProductInput = components['schemas']['ProductInput']
export type Category = components['schemas']['Category']
export type AttributeDefinition = components['schemas']['AttributeDefinition']
export type ProductFilter = NonNullable<operations['listProducts']['parameters']['query']>

const productsKey = (storeId: string) => ['stores', storeId, 'products'] as const
const categoriesKey = (storeId: string) => ['stores', storeId, 'categories'] as const
const path = (storeId: string) => ({ params: { path: { storeId } } })

export function useProducts(storeId: string, query: ProductFilter = {}) {
  return useQuery({
    queryKey: [...productsKey(storeId), query],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/products', {
          params: { path: { storeId }, query },
          signal,
        }),
      ),
  })
}

export function useProduct(storeId: string, productId: string | undefined) {
  return useQuery({
    queryKey: [...productsKey(storeId), 'one', productId],
    enabled: !!productId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/products/{productId}', {
          params: { path: { storeId, productId: productId ?? '' } },
          signal,
        }),
      ),
  })
}

export function useCategories(storeId: string) {
  return useQuery({
    queryKey: categoriesKey(storeId),
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/categories', { ...path(storeId), signal })),
  })
}

export function useAttributes(storeId: string) {
  return useQuery({
    queryKey: ['stores', storeId, 'product-attributes'],
    staleTime: Infinity,
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/stores/{storeId}/product-attributes', { ...path(storeId), signal })),
  })
}

/** A change to products also changes stock lists, so both are refetched. */
function useCatalogChange<A, R>(storeId: string, fn: (arg: A) => Promise<R>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['stores', storeId] }),
  })
}

export function useSaveProduct(storeId: string, productId: string | undefined) {
  return useCatalogChange(storeId, async (body: ProductInput) =>
    productId
      ? unwrap(
          await api.PUT('/stores/{storeId}/products/{productId}', {
            params: { path: { storeId, productId } },
            body,
          }),
        )
      : unwrap(await api.POST('/stores/{storeId}/products', { ...path(storeId), body })),
  )
}

export function useProductAction(storeId: string, productId: string) {
  const p = { params: { path: { storeId, productId } } }
  return useCatalogChange(storeId, async (action: 'discontinue' | 'reactivate' | 'delete') => {
    if (action === 'delete') {
      unwrap(await api.DELETE('/stores/{storeId}/products/{productId}', p))
      return undefined
    }
    if (action === 'discontinue')
      return unwrap(await api.POST('/stores/{storeId}/products/{productId}/discontinue', p))
    return unwrap(await api.POST('/stores/{storeId}/products/{productId}/reactivate', p))
  })
}

export function useCreateCategory(storeId: string) {
  return useCatalogChange(storeId, async (name: string) =>
    unwrap(await api.POST('/stores/{storeId}/categories', { ...path(storeId), body: { name } })),
  )
}

export function useRenameCategory(storeId: string) {
  return useCatalogChange(storeId, async ({ id, name }: { id: string; name: string }) =>
    unwrap(
      await api.PATCH('/stores/{storeId}/categories/{categoryId}', {
        params: { path: { storeId, categoryId: id } },
        body: { name },
      }),
    ),
  )
}

export function useDeleteCategory(storeId: string) {
  return useCatalogChange(storeId, async (id: string) => {
    unwrap(
      await api.DELETE('/stores/{storeId}/categories/{categoryId}', {
        params: { path: { storeId, categoryId: id } },
      }),
    )
  })
}

export function useReorderCategories(storeId: string) {
  return useCatalogChange(storeId, async (ids: string[]) =>
    unwrap(
      await api.PUT('/stores/{storeId}/categories/order', { ...path(storeId), body: { ids } }),
    ),
  )
}
