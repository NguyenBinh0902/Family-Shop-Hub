import { useState } from 'react'

import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { formatMoney } from '@/lib/format/format'

import type { PosOptionGroup, PosProduct } from './api'
import { chosenOptions, type CartOption } from './cart'

/** What a group still needs before the dish goes in the cart, or undefined. */
function missing(g: PosOptionGroup, picked: Set<string>): string | undefined {
  if (g.required && !g.options.some((o) => picked.has(o.id))) return `Chọn ${g.name}`
  return undefined
}

/**
 * UC-10 at the till (M7 plan §6): a dish with options opens this sheet. A
 * group that takes one is a list of radios, preset to its first option when
 * required (a size is always chosen); one that takes several is checkboxes,
 * which stop at its maximum (Q6). The price follows the choice.
 */
export function OptionSheet(props: {
  product: PosProduct
  onClose: () => void
  onAdd: (options: CartOption[]) => void
}) {
  const groups = props.product.optionGroups
  const [picked, setPicked] = useState<Set<string>>(
    () =>
      new Set(
        groups.flatMap((g) =>
          g.selection === 'SINGLE' && g.required && g.options[0] ? [g.options[0].id] : [],
        ),
      ),
  )
  const options = chosenOptions(groups, picked)
  const price = props.product.sellPrice + options.reduce((sum, o) => sum + o.priceDelta, 0)
  const need = groups.map((g) => missing(g, picked)).find(Boolean)

  function choose(g: PosOptionGroup, id: string, on: boolean) {
    const next = new Set(picked)
    if (g.selection === 'SINGLE') for (const o of g.options) next.delete(o.id)
    if (on) next.add(id)
    else next.delete(id)
    setPicked(next)
  }

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom" className="max-h-[85dvh] sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{props.product.name}</SheetTitle>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-4 overflow-y-auto px-4">
          {groups.map((g) => {
            const count = g.options.filter((o) => picked.has(o.id)).length
            const full =
              g.selection === 'MULTI' && g.maxSelect !== undefined && count >= g.maxSelect
            return (
              <fieldset key={g.id} className="flex flex-col">
                <legend className="mb-1 flex w-full justify-between text-sm font-medium">
                  <span>
                    {g.name}
                    {g.required && <span className="text-destructive"> *</span>}
                  </span>
                  <span className="text-muted-foreground font-normal">
                    {g.selection === 'SINGLE' ? 'Chọn 1' : `Tối đa ${String(g.maxSelect ?? '')}`}
                  </span>
                </legend>
                {g.selection === 'SINGLE' && !g.required && (
                  <label className="flex min-h-11 items-center gap-3">
                    <input
                      type="radio"
                      className="size-5"
                      name={g.id}
                      checked={count === 0}
                      onChange={() => {
                        const next = new Set(picked)
                        for (const o of g.options) next.delete(o.id)
                        setPicked(next)
                      }}
                    />
                    <span className="flex-1">Không</span>
                  </label>
                )}
                {g.options.map((o) => {
                  const on = picked.has(o.id)
                  return (
                    <label key={o.id} className="flex min-h-11 items-center gap-3">
                      <input
                        type={g.selection === 'SINGLE' ? 'radio' : 'checkbox'}
                        className="size-5"
                        name={g.id}
                        checked={on}
                        disabled={!on && full}
                        onChange={(e) => {
                          choose(g, o.id, e.target.checked)
                        }}
                      />
                      <span className="flex-1">{o.name}</span>
                      {o.priceDelta > 0 && (
                        <span className="text-muted-foreground text-sm">
                          +{formatMoney(o.priceDelta)}
                        </span>
                      )}
                    </label>
                  )
                })}
                {full && (
                  <p className="text-muted-foreground text-sm">
                    Đã chọn đủ {String(g.maxSelect)}; bỏ bớt để chọn cái khác.
                  </p>
                )}
              </fieldset>
            )
          })}
        </div>
        <div className="border-t p-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          {need && <p className="text-destructive mb-2 text-sm">{need}</p>}
          <Button
            className="h-12 w-full text-base"
            disabled={!!need}
            onClick={() => {
              props.onAdd(options)
            }}
          >
            Thêm vào giỏ · {formatMoney(price)}
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}
