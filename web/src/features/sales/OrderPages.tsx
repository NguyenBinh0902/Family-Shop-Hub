import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import {
  formatDate,
  formatDateTime,
  formatMoney,
  formatTime,
  todayInVietnam,
} from '@/lib/format/format'
import { can } from '@/lib/permissions'
import { formatQuantity } from '@/lib/quantity'
import { charCount } from '@/lib/text'

import { useCancelOrder, useOrder, useOrders, type OrderStatus } from './api'
import { orderStatusLabel, payLabel } from './labels'
import { formatDay, optionText, orderReceipt } from './receipt'
import { ReceiptActions } from './ReceiptActions'

const rowClass = 'hover:bg-muted flex min-h-14 items-center justify-between gap-3 px-3 py-2'

/**
 * One business day's orders, newest first (Q16); staff see their own (Q2).
 * ?date=2026-12-01 picks the day, today in Vietnam by default.
 */
export function OrdersPage() {
  const { storeId = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const date = params.get('date') ?? todayInVietnam()
  const status = (params.get('status') ?? undefined) as OrderStatus | undefined
  const pages = useOrders(storeId, date, status)
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  const set = (k: string, v: string | undefined) => {
    const next = new URLSearchParams(params)
    if (v) next.set(k, v)
    else next.delete(k)
    setParams(next, { replace: true })
  }
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-xl font-semibold">Đơn bán</h1>
        <Button asChild className="h-11">
          <Link to={`/stores/${storeId}/pos`}>Bán hàng</Link>
        </Button>
      </div>
      <Field
        label="Ngày"
        type="date"
        value={date}
        max={todayInVietnam()}
        onChange={(e) => {
          set('date', e.target.value || undefined)
        }}
      />
      <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Trạng thái">
        {([undefined, 'COMPLETED', 'CANCELLED'] as const).map((s) => (
          <button
            key={s ?? 'all'}
            type="button"
            role="radio"
            aria-checked={status === s}
            className={`h-11 rounded-lg border text-sm ${status === s ? 'border-primary ring-primary ring-2' : ''}`}
            onClick={() => {
              set('status', s)
            }}
          >
            {s ? orderStatusLabel[s] : 'Tất cả'}
          </button>
        ))}
      </div>
      <FormError message={pages.isError ? errorMessage(pages.error) : undefined} />
      {pages.isSuccess && items.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">
          Không có đơn nào ngày {formatDate(`${date}T12:00:00+07:00`)}.
        </p>
      )}
      {items.length > 0 && (
        <ul className="flex flex-col divide-y rounded-xl border">
          {items.map((o) => (
            <li key={o.id}>
              <Link to={`/stores/${storeId}/orders/${o.id}`} className={rowClass}>
                <span className="flex min-w-0 flex-col">
                  <span className="font-medium">
                    {o.number} · {formatTime(o.completedAt ?? o.createdAt)}
                  </span>
                  <span className="text-muted-foreground truncate text-sm">
                    {o.sellerName}
                    {o.customerName && ` · ${o.customerName}`}
                  </span>
                </span>
                <span className="flex flex-col items-end">
                  <span
                    className={`font-semibold ${o.status === 'CANCELLED' ? 'text-muted-foreground line-through' : ''}`}
                  >
                    {formatMoney(o.total)}
                  </span>
                  {o.status === 'CANCELLED' && (
                    <span className="text-destructive text-xs">Đã hủy</span>
                  )}
                </span>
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
    </section>
  )
}

/** UC-21: an order as sold, with its cancellation if any; managers can cancel it (UC-20). */
export function OrderPage() {
  const { storeId = '', orderId = '' } = useParams()
  const store = useStore(storeId)
  const order = useOrder(storeId, orderId)
  const [cancelling, setCancelling] = useState(false)
  if (order.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (order.isError) return <p className="text-destructive p-4">{errorMessage(order.error)}</p>
  const o = order.data
  const canCancel =
    o.status === 'COMPLETED' &&
    !!store.data &&
    store.data.status === 'ACTIVE' &&
    can(store.data.role, 'sale.cancel')
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <div>
        <h1 className="text-xl font-semibold">Đơn {o.number}</h1>
        <p className="text-muted-foreground text-sm">
          {formatDateTime(o.completedAt ?? o.createdAt)} · {o.sellerName}
        </p>
        {o.customer && (
          // M5 Q14: the customer as at the sale; the link opens them as they are now.
          <Link
            to={`/stores/${storeId}/customers/${o.customer.id}`}
            className="text-primary flex min-h-11 items-center text-sm"
          >
            Khách: {o.customer.name}
            {o.customer.phone && ` · ${o.customer.phone}`}
          </Link>
        )}
      </div>
      {o.reversal && (
        <div className="border-destructive/40 rounded-xl border p-3 text-sm" role="status">
          <p className="text-destructive font-semibold">ĐÃ HỦY</p>
          <p>
            {formatDateTime(o.reversal.cancelledAt)} · {o.reversal.cancelledByName}
          </p>
          <p>Lý do: {o.reversal.reason}</p>
        </div>
      )}
      <ul className="flex flex-col divide-y rounded-xl border">
        {o.lines.map((l) => (
          <li key={l.lineNo} className="flex justify-between gap-3 px-3 py-2">
            <span className="flex min-w-0 flex-col">
              <span className="font-medium">{l.productName}</span>
              {l.options.length > 0 && <span className="text-sm">{optionText(l.options)}</span>}
              <span className="text-muted-foreground text-sm">
                {formatQuantity(l.quantity)} {l.unit} × {formatMoney(l.unitPrice)}
              </span>
              {l.serial && (
                <span className="text-muted-foreground font-mono text-xs">IMEI {l.serial}</span>
              )}
              {l.warrantyUntil && (
                <span className="text-muted-foreground text-xs">
                  Bảo hành đến {formatDay(l.warrantyUntil)}
                </span>
              )}
            </span>
            <span className="font-medium">{formatMoney(l.lineTotal)}</span>
          </li>
        ))}
      </ul>
      <dl className="flex flex-col gap-1">
        <div className="flex justify-between">
          <dt>Tạm tính</dt>
          <dd>{formatMoney(o.subtotal)}</dd>
        </div>
        {o.discountAmount > 0 && (
          <div className="flex justify-between">
            <dt>Giảm giá{o.discount.type === 'PERCENT' && ` ${String(o.discount.value)}%`}</dt>
            <dd>−{formatMoney(o.discountAmount)}</dd>
          </div>
        )}
        <div
          className={`flex justify-between text-lg font-semibold ${o.reversal ? 'line-through' : ''}`}
        >
          <dt>Tổng</dt>
          <dd>{formatMoney(o.total)}</dd>
        </div>
        {o.payments.map((p, i) => (
          <div key={i} className="text-muted-foreground flex flex-col text-sm">
            <div className="flex justify-between gap-3">
              <dt>
                {payLabel[p.method]}
                {p.accountName && ` · ${p.accountName}`}
              </dt>
              <dd>{formatMoney(p.amount)}</dd>
            </div>
            {p.tendered !== undefined && (
              <p>
                Khách đưa {formatMoney(p.tendered)}
                {p.change > 0 && ` · thối ${formatMoney(p.change)}`}
              </p>
            )}
          </div>
        ))}
      </dl>
      {o.note && <p className="text-sm">Ghi chú: {o.note}</p>}
      <ReceiptActions receipt={orderReceipt(o)} showPaper />
      {canCancel && (
        <Button
          variant="outline"
          className="text-destructive h-11"
          onClick={() => {
            setCancelling(true)
          }}
        >
          Hủy đơn
        </Button>
      )}
      <CancelSheet
        storeId={storeId}
        orderId={o.id}
        number={o.number}
        open={cancelling}
        onOpenChange={setCancelling}
      />
    </section>
  )
}

/**
 * UC-20: the reason is required; stock goes back and today's revenue drops.
 * A debt not yet collected is dropped with it; once some is collected the
 * server refuses with DEBT_COLLECTED and says why (M5 Q9).
 */
function CancelSheet(props: {
  storeId: string
  orderId: string
  number: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const cancel = useCancelOrder(props.storeId, props.orderId)
  const [reason, setReason] = useState('')
  const [local, setLocal] = useState<string>()
  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent side="bottom">
        <SheetHeader>
          <SheetTitle>Hủy đơn {props.number}?</SheetTitle>
        </SheetHeader>
        <div className="flex flex-col gap-3 px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          <p className="text-muted-foreground text-sm">
            Hàng trả lại kho và doanh thu hôm nay giảm theo. Đơn đã hủy không khôi phục được.
          </p>
          <Field
            label="Lý do hủy"
            value={reason}
            error={local ?? fieldError(cancel.error, 'reason')}
            onChange={(e) => {
              setReason(e.target.value)
            }}
          />
          <FormError message={formError(cancel.error)} />
          <Button
            variant="destructive"
            className="h-12 text-base"
            disabled={cancel.isPending}
            onClick={() => {
              const n = charCount(reason.trim())
              if (n === 0 || n > 500) {
                setLocal(n === 0 ? 'Nhập lý do hủy' : 'Lý do dài quá 500 ký tự')
                return
              }
              setLocal(undefined)
              cancel.mutate(reason.trim(), {
                onSuccess: () => {
                  props.onOpenChange(false)
                },
              })
            }}
          >
            {cancel.isPending ? 'Đang hủy…' : 'Hủy đơn'}
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}
