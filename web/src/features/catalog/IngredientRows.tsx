import { Plus, X } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

import type { Product } from './api'
import type { IngredientRow } from './ingredients'

/**
 * Ingredients and their amount per serving (UC-10, UC-11): counted
 * products of the store, one row each, the amount in the ingredient's
 * unit. errorOf gives the server's message for a row.
 */
export function IngredientRows(props: {
  label: string
  rows: IngredientRow[]
  products: Product[]
  max: number
  errorOf: (index: number) => string | undefined
  onChange: (rows: IngredientRow[]) => void
}) {
  const used = new Set(props.rows.map((r) => r.productId))
  const unitOf = (id: string) => props.products.find((p) => p.id === id)?.unit ?? ''
  const set = (i: number, row: Partial<IngredientRow>) => {
    props.onChange(props.rows.map((r, j) => (j === i ? { ...r, ...row } : r)))
  }
  return (
    <fieldset className="flex min-w-0 flex-col gap-2">
      <legend className="mb-1.5 text-sm font-medium">{props.label}</legend>
      {props.rows.map((r, i) => (
        <div key={i} className="flex flex-col gap-1">
          <div className="flex items-center gap-2">
            <select
              aria-label={`Nguyên liệu ${String(i + 1)}`}
              className="border-input bg-background h-11 min-w-0 flex-1 rounded-lg border px-2 text-base"
              value={r.productId}
              onChange={(e) => {
                set(i, { productId: e.target.value })
              }}
            >
              <option value="">Chọn nguyên liệu</option>
              {props.products
                .filter((p) => p.id === r.productId || !used.has(p.id))
                .map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
            </select>
            <Input
              inputMode="decimal"
              aria-label={`Định lượng nguyên liệu ${String(i + 1)}`}
              className="h-11 w-20 text-center text-base"
              value={r.quantity}
              onChange={(e) => {
                set(i, { quantity: e.target.value })
              }}
            />
            <span className="text-muted-foreground w-8 truncate text-sm">
              {unitOf(r.productId)}
            </span>
            <Button
              type="button"
              variant="ghost"
              className="size-11 shrink-0"
              aria-label={`Bỏ nguyên liệu ${String(i + 1)}`}
              onClick={() => {
                props.onChange(props.rows.filter((_, j) => j !== i))
              }}
            >
              <X aria-hidden />
            </Button>
          </div>
          {props.errorOf(i) && <p className="text-destructive text-sm">{props.errorOf(i)}</p>}
        </div>
      ))}
      {props.rows.length < props.max && (
        <Button
          type="button"
          variant="outline"
          className="h-11 self-start"
          onClick={() => {
            props.onChange([...props.rows, { productId: '', quantity: '' }])
          }}
        >
          <Plus aria-hidden /> Thêm nguyên liệu
        </Button>
      )}
      {props.products.length === 0 && (
        <p className="text-muted-foreground text-sm">
          Chưa có nguyên liệu: thêm sản phẩm &quot;Theo số lượng&quot; ở tab Sản phẩm.
        </p>
      )}
    </fieldset>
  )
}
