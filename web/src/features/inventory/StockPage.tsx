import { ClipboardCheck, History, PackagePlus } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { can } from '@/lib/permissions'
import { formatQuantity } from '@/lib/quantity'

import { useProductUnits, useStock, type StockItem } from './api'
import { serialStatusLabel } from './labels'

/**
 * UC-15: the Kho tab. On-hand stock, a "Sắp hết" filter, cost for those who
 * may see it, and the doors to receiving, counting and their history.
 * Serial products show their units in stock and held; a tap lists them
 * (M6 plan Q8).
 */
export function StockPage() {
  const { storeId = '' } = useParams()
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const filter = params.get('filter') === 'low' ? 'low' : 'all'
  const store = useStore(storeId).data
  const stock = useStock(storeId, filter)
  const [picked, setPicked] = useState<Set<string>>(new Set())
  const role = store?.role ?? 'STAFF'
  const receive = can(role, 'stock.receive') && store?.status === 'ACTIVE'
  // Counts are of counted stock only: a motorbike shop has none (M6).
  const adjust = can(role, 'stock.adjust') && !!store?.capabilities.includes('inv.quantity')
  const [units, setUnits] = useState<StockItem>()

  function toggle(id: string) {
    const next = new Set(picked)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    setPicked(next)
  }

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Kho</h1>
      <div className="grid grid-cols-2 gap-2">
        {receive && (
          <Button asChild className="h-11">
            <Link to={`/stores/${storeId}/receipts/new`}>
              <PackagePlus aria-hidden /> Nhập hàng
            </Link>
          </Button>
        )}
        {adjust && store?.status === 'ACTIVE' && (
          <Button asChild variant="outline" className="h-11">
            <Link to={`/stores/${storeId}/counts/new`}>
              <ClipboardCheck aria-hidden /> Kiểm kê
            </Link>
          </Button>
        )}
        {receive && (
          <Button asChild variant="ghost" className="h-11">
            <Link to={`/stores/${storeId}/receipts`}>
              <History aria-hidden /> Phiếu nhập
            </Link>
          </Button>
        )}
        {adjust && (
          <Button asChild variant="ghost" className="h-11">
            <Link to={`/stores/${storeId}/counts`}>
              <History aria-hidden /> Phiếu kiểm kê
            </Link>
          </Button>
        )}
      </div>
      <div
        className="bg-muted grid grid-cols-2 rounded-lg p-1"
        role="group"
        aria-label="Lọc tồn kho"
      >
        {(['all', 'low'] as const).map((f) => (
          <button
            key={f}
            type="button"
            aria-pressed={filter === f}
            className={`h-9 rounded-md text-sm ${filter === f ? 'bg-background font-medium shadow-sm' : ''}`}
            onClick={() => {
              setParams(f === 'low' ? { filter: 'low' } : {}, { replace: true })
            }}
          >
            {f === 'low' ? 'Sắp hết' : 'Tất cả'}
          </button>
        ))}
      </div>
      <FormError message={stock.isError ? errorMessage(stock.error) : undefined} />
      {stock.data?.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">
          {filter === 'low' ? 'Không có sản phẩm nào sắp hết.' : 'Chưa có sản phẩm theo dõi tồn.'}
        </p>
      )}
      <ul className="flex flex-col divide-y rounded-xl border">
        {stock.data?.map((s) => (
          <li key={s.productId} className="flex min-h-14 items-center gap-3 px-3 py-2">
            {receive && (
              <input
                type="checkbox"
                className="size-5 shrink-0"
                aria-label={`Chọn ${s.name} để nhập hàng`}
                checked={picked.has(s.productId)}
                onChange={() => {
                  toggle(s.productId)
                }}
              />
            )}
            <button
              type="button"
              className="flex min-w-0 flex-1 flex-col text-left disabled:cursor-default"
              disabled={!s.serial}
              aria-label={s.serial ? `Xem các máy ${s.name}` : undefined}
              onClick={() => {
                setUnits(s)
              }}
            >
              <span className="truncate font-medium">
                {s.name}
                {!s.active && (
                  <span className="text-muted-foreground font-normal"> · ngừng bán</span>
                )}
              </span>
              {s.avgCost !== undefined && (
                <span className="text-muted-foreground text-sm">
                  Giá vốn {formatMoney(s.avgCost)}/{s.unit}
                </span>
              )}
              {s.serial && (
                <span className="text-muted-foreground text-sm">
                  {s.serial.reserved > 0 && `${String(s.serial.reserved)} máy giữ cọc`}
                  {s.serial.reserved > 0 && s.serial.value !== undefined && ' · '}
                  {s.serial.value !== undefined && `Giá trị ${formatMoney(s.serial.value)}`}
                </span>
              )}
            </button>
            <span className="shrink-0 text-right">
              <span className={s.low ? 'text-destructive font-semibold' : ''}>
                {formatQuantity(s.onHand)} {s.serial ? 'máy' : s.unit}
              </span>
              {s.low && <span className="text-destructive block text-xs font-medium">Sắp hết</span>}
            </span>
          </li>
        ))}
      </ul>
      {units && (
        <UnitsSheet
          storeId={storeId}
          item={units}
          onClose={() => {
            setUnits(undefined)
          }}
        />
      )}
      {picked.size > 0 && (
        <Button
          className="sticky bottom-20 h-11 text-base shadow-lg"
          onClick={() => {
            void navigate(`/stores/${storeId}/receipts/new?products=${[...picked].join(',')}`)
          }}
        >
          Nhập hàng {picked.size} sản phẩm đã chọn
        </Button>
      )}
    </section>
  )
}

/** The units of a serial product, in stock and held (UC-18). */
function UnitsSheet(props: { storeId: string; item: StockItem; onClose: () => void }) {
  const units = useProductUnits(props.storeId, props.item.productId)
  const shown = (units.data ?? []).filter((u) => u.status === 'IN_STOCK' || u.status === 'RESERVED')
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom" className="max-h-[85dvh]">
        <SheetHeader>
          <SheetTitle>{props.item.name}</SheetTitle>
        </SheetHeader>
        <ul className="flex flex-col divide-y overflow-y-auto px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          {shown.map((u) => (
            <li key={u.id} className="flex min-h-12 items-center justify-between gap-3 py-2">
              <span className="flex min-w-0 flex-col">
                <span className="truncate font-mono text-sm">{u.serial}</span>
                {u.unitCost !== undefined && (
                  <span className="text-muted-foreground text-xs">
                    Giá nhập {formatMoney(u.unitCost)}
                  </span>
                )}
              </span>
              <span
                className={`shrink-0 text-sm ${u.status === 'RESERVED' ? 'text-amber-700' : ''}`}
              >
                {serialStatusLabel[u.status]}
              </span>
            </li>
          ))}
          {units.isSuccess && shown.length === 0 && (
            <li className="text-muted-foreground py-4 text-center">Không có máy nào trong kho.</li>
          )}
        </ul>
      </SheetContent>
    </Sheet>
  )
}
