import { Plus } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { usePosCatalog, type PosProduct } from '@/features/sales/api'
import { UnitSheet } from '@/features/sales/UnitSheet'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { formatDate, formatMoney } from '@/lib/format/format'

import { useDeposits, type DepositStatus } from './api'
import { DepositSheet } from './DepositSheet'
import { depositStatusLabel } from './labels'

const statuses: DepositStatus[] = ['ACTIVE', 'APPLIED', 'CANCELLED']

/**
 * The store's deposits (UC-19), "Đang giữ" first; "Nhận cọc" picks the
 * product, then the phone, then takes the deposit (M6 plan Q4).
 */
export function DepositsPage() {
  const { storeId = '' } = useParams()
  const store = useStore(storeId)
  const [params, setParams] = useSearchParams()
  const status = (params.get('status') ?? 'ACTIVE') as DepositStatus
  const pages = useDeposits(storeId, status)
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  const [taking, setTaking] = useState(false)
  const writable = store.data?.status === 'ACTIVE'
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-xl font-semibold">Phiếu cọc</h1>
        {writable && (
          <Button
            className="h-11"
            onClick={() => {
              setTaking(true)
            }}
          >
            <Plus aria-hidden /> Nhận cọc
          </Button>
        )}
      </div>
      <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Trạng thái">
        {statuses.map((s) => (
          <button
            key={s}
            type="button"
            role="radio"
            aria-checked={status === s}
            className={`h-11 rounded-lg border text-sm ${status === s ? 'border-primary ring-primary ring-2' : ''}`}
            onClick={() => {
              setParams(s === 'ACTIVE' ? {} : { status: s }, { replace: true })
            }}
          >
            {depositStatusLabel[s]}
          </button>
        ))}
      </div>
      <FormError message={pages.isError ? errorMessage(pages.error) : undefined} />
      {pages.isSuccess && items.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">Không có phiếu cọc nào.</p>
      )}
      {items.length > 0 && (
        <ul className="flex flex-col divide-y rounded-xl border">
          {items.map((d) => (
            <li key={d.id}>
              <Link
                to={`/stores/${storeId}/deposits/${d.id}`}
                className="hover:bg-muted flex min-h-14 items-center justify-between gap-3 px-3 py-2"
              >
                <span className="flex min-w-0 flex-col">
                  <span className="font-medium">{d.customerName}</span>
                  <span className="text-muted-foreground truncate text-sm">
                    {d.productName} · <span className="font-mono">{d.serial}</span>
                  </span>
                  <span className="text-muted-foreground text-xs">{formatDate(d.createdAt)}</span>
                </span>
                <span className="shrink-0 font-semibold">{formatMoney(d.amount)}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
      {pages.hasNextPage && (
        <Button
          variant="outline"
          className="h-11"
          disabled={pages.isFetchingNextPage}
          onClick={() => {
            void pages.fetchNextPage()
          }}
        >
          Xem thêm
        </Button>
      )}
      {taking && (
        <TakeDeposit
          storeId={storeId}
          onClose={() => {
            setTaking(false)
          }}
        />
      )}
    </section>
  )
}

/** Product, then phone, then the deposit form. */
function TakeDeposit(props: { storeId: string; onClose: () => void }) {
  const catalog = usePosCatalog(props.storeId)
  const [product, setProduct] = useState<PosProduct>()
  const [unit, setUnit] = useState<{ id: string; serial: string }>()
  const serial = (catalog.data?.products ?? []).filter(
    (p) => p.stockTracking === 'SERIAL' && Number(p.onHand ?? 0) > 0,
  )
  if (product && unit) {
    return (
      <DepositSheet storeId={props.storeId} product={product} unit={unit} onClose={props.onClose} />
    )
  }
  if (product) {
    return (
      <UnitSheet
        storeId={props.storeId}
        product={product}
        inCart={new Set()}
        onClose={props.onClose}
        extra={(u) => (
          <Button
            variant="outline"
            className="h-11"
            onClick={() => {
              setUnit(u)
            }}
          >
            Nhận cọc
          </Button>
        )}
      />
    )
  }
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom" className="max-h-[85dvh]">
        <SheetHeader>
          <SheetTitle>Cọc máy nào?</SheetTitle>
        </SheetHeader>
        <ul className="flex flex-col divide-y overflow-y-auto px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          {serial.map((p) => (
            <li key={p.id}>
              <button
                type="button"
                className="hover:bg-muted flex min-h-14 w-full items-center justify-between gap-3 text-left"
                onClick={() => {
                  setProduct(p)
                }}
              >
                <span className="font-medium">{p.name}</span>
                <span className="text-muted-foreground text-sm">còn {p.onHand} máy</span>
              </button>
            </li>
          ))}
          {catalog.isSuccess && serial.length === 0 && (
            <li className="text-muted-foreground py-4 text-center">Không có máy nào trong kho.</li>
          )}
        </ul>
      </SheetContent>
    </Sheet>
  )
}
