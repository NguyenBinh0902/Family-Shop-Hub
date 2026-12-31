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

export type OptionGroup = components['schemas']['OptionGroup']
export type OptionGroupInput = components['schemas']['OptionGroupInput']
export type Recipe = components['schemas']['Recipe']
export type RecipeInput = components['schemas']['RecipeInput']

const optionGroupsKey = (storeId: string) => ['stores', storeId, 'option-groups'] as const

/** UC-10: the store's option groups in display order; archived ones only when asked. */
export function useOptionGroups(storeId: string, includeArchived = false) {
  return useQuery({
    queryKey: [...optionGroupsKey(storeId), includeArchived],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/option-groups', {
          params: { path: { storeId }, query: includeArchived ? { includeArchived } : {} },
          signal,
        }),
      ),
  })
}

export function useSaveOptionGroup(storeId: string, groupId: string | undefined) {
  return useCatalogChange(storeId, async (body: OptionGroupInput) =>
    groupId
      ? unwrap(
          await api.PUT('/stores/{storeId}/option-groups/{groupId}', {
            params: { path: { storeId, groupId } },
            body,
          }),
        )
      : unwrap(await api.POST('/stores/{storeId}/option-groups', { ...path(storeId), body })),
  )
}

/** Deletes a group, or archives it when an order already took one of its options (Q5). */
export function useDeleteOptionGroup(storeId: string) {
  return useCatalogChange(storeId, async (groupId: string) => {
    unwrap(
      await api.DELETE('/stores/{storeId}/option-groups/{groupId}', {
        params: { path: { storeId, groupId } },
      }),
    )
  })
}

export function useReorderOptionGroups(storeId: string) {
  return useCatalogChange(storeId, async (ids: string[]) =>
    unwrap(
      await api.PUT('/stores/{storeId}/option-groups/order', { ...path(storeId), body: { ids } }),
    ),
  )
}

/** The groups a product offers at the till, in order (UC-10). */
export function useProductOptionGroups(storeId: string, productId: string, enabled: boolean) {
  return useQuery({
    queryKey: [...productsKey(storeId), 'one', productId, 'option-groups'],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/products/{productId}/option-groups', {
          params: { path: { storeId, productId } },
          signal,
        }),
      ),
  })
}

export function useSetProductOptionGroups(storeId: string) {
  return useCatalogChange(storeId, async (arg: { productId: string; groupIds: string[] }) =>
    unwrap(
      await api.PUT('/stores/{storeId}/products/{productId}/option-groups', {
        params: { path: { storeId, productId: arg.productId } },
        body: { groupIds: arg.groupIds },
      }),
    ),
  )
}

/** UC-11: a product's recipe; the estimated cost comes only with cost.view. */
export function useRecipe(storeId: string, productId: string) {
  return useQuery({
    queryKey: [...productsKey(storeId), 'one', productId, 'recipe'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/stores/{storeId}/products/{productId}/recipe', {
          params: { path: { storeId, productId } },
          signal,
        }),
      ),
  })
}

export function useSetRecipe(storeId: string, productId: string) {
  return useCatalogChange(storeId, async (body: RecipeInput) =>
    unwrap(
      await api.PUT('/stores/{storeId}/products/{productId}/recipe', {
        params: { path: { storeId, productId } },
        body,
      }),
    ),
  )
}
