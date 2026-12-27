import { Search } from 'lucide-react'
import { useState } from 'react'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useProductUnits, type SerialUnit } from '@/features/inventory/api'
import { errorMessage } from '@/lib/api/client'
import { normalizeSerial } from '@/lib/serial'

import type { PosProduct } from './api'

/**
 * The units of a serial product in stock, at the till (UC-18, M6 plan Q3):
 * search by serial, pick one or several. Units already in the cart are
 * marked. extra renders more per unit (taking a deposit, UC-19).
 */
export function UnitSheet(props: {
  storeId: string
  product: PosProduct
  inCart: Set<string>
  onClose: () => void
  /** Without it the sheet only offers extra per unit (taking a deposit). */
  onAdd?: (units: SerialUnit[]) => void
  extra?: (unit: SerialUnit) => React.ReactNode
}) {
  const units = useProductUnits(props.storeId, props.product.id, 'IN_STOCK')
  const [q, setQ] = useState('')
  const [picked, setPicked] = useState<Set<string>>(new Set())
  const key = normalizeSerial(q)
  const shown = (units.data ?? []).filter((u) => u.serial.includes(key))

  function toggle(id: string) {
    const next = new Set(picked)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    setPicked(next)
  }

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom" className="h-[85dvh] max-h-[85dvh] sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{props.product.name}</SheetTitle>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-3 overflow-y-auto px-4">
          <div className="relative">
            <Search className="text-muted-foreground absolute top-3.5 left-3 size-4" aria-hidden />
            <Input
              type="search"
              aria-label="Tìm máy theo IMEI/số khung"
              placeholder="IMEI/số khung"
              className="h-11 pl-9 text-base"
              autoComplete="off"
              value={q}
              onChange={(e) => {
                setQ(e.target.value)
              }}
              onKeyDown={(e) => {
                // A scanner ends with Enter: one exact match is picked.
                if (e.key !== 'Enter') return
                e.preventDefault()
                const exact = shown.find((u) => u.serial === key)
                if (exact && !props.inCart.has(exact.id)) {
                  setPicked(new Set(picked).add(exact.id))
                  setQ('')
                }
              }}
            />
          </div>
          <FormError message={units.isError ? errorMessage(units.error) : undefined} />
          <ul className="flex flex-col divide-y rounded-xl border empty:hidden">
            {shown.map((u) => {
              const inCart = props.inCart.has(u.id)
              return (
                <li key={u.id} className="flex min-h-12 items-center gap-3 px-3 py-1">
                  <label className="flex min-h-11 flex-1 items-center gap-3">
                    {props.onAdd && (
                      <input
                        type="checkbox"
                        className="size-5"
                        disabled={inCart}
                        checked={inCart || picked.has(u.id)}
                        onChange={() => {
                          toggle(u.id)
                        }}
                      />
                    )}
                    <span className="font-mono text-sm">{u.serial}</span>
                    {inCart && <span className="text-muted-foreground text-xs">trong giỏ</span>}
                  </label>
                  {!inCart && props.extra?.(u)}
                </li>
              )
            })}
          </ul>
          {units.isSuccess && shown.length === 0 && (
            <p className="text-muted-foreground text-center text-sm">
              {key ? 'Không có máy nào khớp.' : 'Hết máy trong kho.'}
            </p>
          )}
        </div>
        {props.onAdd && (
          <div className="border-t p-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
            <Button
              className="h-12 w-full text-base"
              disabled={picked.size === 0}
              onClick={() => {
                props.onAdd?.((units.data ?? []).filter((u) => picked.has(u.id)))
              }}
            >
              Thêm {picked.size} máy vào giỏ
            </Button>
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}
