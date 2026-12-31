import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { fieldError, formError, lineField } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { can } from '@/lib/permissions'
import { parseQuantityInput } from '@/lib/quantity'

import { useProduct, useProducts, useRecipe, useSetRecipe, type Recipe } from './api'
import { IngredientRows } from './IngredientRows'
import { ingredientInput } from './ingredients'

/**
 * UC-11: what one serving of a product takes from stock. Those who see
 * costs also see what a serving is estimated to cost (M7 plan Q7).
 */
export function RecipePage() {
  const { storeId = '', productId = '' } = useParams()
  const product = useProduct(storeId, productId)
  const recipe = useRecipe(storeId, productId)
  const store = useStore(storeId)
  if (product.isPending || recipe.isPending || store.isPending)
    return <p className="text-muted-foreground p-4">Đang tải…</p>
  const err = product.error ?? recipe.error ?? store.error
  if (err || !product.data || !recipe.data || !store.data)
    return <p className="text-destructive p-4">{errorMessage(err)}</p>
  return (
    <RecipeForm
      key={productId}
      storeId={storeId}
      productId={productId}
      name={product.data.name}
      recipe={recipe.data}
      seesCost={can(store.data.role, 'cost.view')}
    />
  )
}

function RecipeForm(props: {
  storeId: string
  productId: string
  name: string
  recipe: Recipe
  seesCost: boolean
}) {
  const navigate = useNavigate()
  const save = useSetRecipe(props.storeId, props.productId)
  const ingredients = useProducts(props.storeId, { status: 'ACTIVE', stockTracking: 'QUANTITY' })
  const [rows, setRows] = useState(
    props.recipe.lines.map((l) => ({ productId: l.productId, quantity: l.quantity })),
  )
  const [bad, setBad] = useState<number>()
  // The cost shown is the one saved: it is worked out by the server.
  const shown = save.data ?? props.recipe

  function submit() {
    const input = ingredientInput(rows, parseQuantityInput)
    if ('bad' in input) {
      setBad(input.bad)
      return
    }
    setBad(undefined)
    save.mutate(input)
  }

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">Công thức · {props.name}</h1>
      <p className="text-muted-foreground text-sm">
        Lượng nguyên liệu cho một phần. Bán món thì kho tự trừ theo công thức; sửa công thức không
        đổi các đơn đã bán.
      </p>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        <IngredientRows
          label="Nguyên liệu"
          rows={rows}
          products={ingredients.data ?? []}
          max={30}
          errorOf={(i) =>
            (i === bad
              ? 'Chọn nguyên liệu và nhập định lượng, tối đa 3 chữ số thập phân'
              : undefined) ??
            fieldError(save.error, lineField(i, 'productId')) ??
            fieldError(save.error, lineField(i, 'quantity'))
          }
          onChange={setRows}
        />
        {props.seesCost && shown.lines.length > 0 && (
          <div className="rounded-xl border p-3 text-sm">
            {shown.estimatedCost !== undefined ? (
              <p>
                Giá vốn ước tính một phần: <b>{formatMoney(shown.estimatedCost)}</b>
              </p>
            ) : (
              <p className="text-muted-foreground">
                Chưa ước tính được giá vốn: có nguyên liệu chưa nhập kho có giá.
              </p>
            )}
          </div>
        )}
        <FormError message={formError(save.error)} />
        {save.isSuccess && <p className="text-sm text-green-700">Đã lưu công thức.</p>}
        <Button type="submit" className="h-11 text-base" disabled={save.isPending}>
          Lưu công thức
        </Button>
        <Button
          type="button"
          variant="outline"
          className="h-11"
          onClick={() => {
            void navigate(`/stores/${props.storeId}/products/${props.productId}`)
          }}
        >
          Về sản phẩm
        </Button>
      </form>
    </section>
  )
}
