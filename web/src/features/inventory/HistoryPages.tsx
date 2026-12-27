import { Link, useParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { errorMessage } from '@/lib/api/client'
import { formatDateTime, formatMoney } from '@/lib/format/format'
import { formatQuantity } from '@/lib/quantity'

import { useCount, useCounts, useReceipt, useReceipts } from './api'
import { paymentLabel } from './labels'

const rowClass = 'hover:bg-muted flex min-h-14 items-center justify-between gap-3 px-3 py-2'

/** UC-12: purchase receipts, newest first, a page more on "Xem thêm". */
export function ReceiptsPage() {
  const { storeId = '' } = useParams()
  const pages = useReceipts(storeId)
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Phiếu nhập hàng</h1>
      <FormError message={pages.isError ? errorMessage(pages.error) : undefined} />
      {pages.isSuccess && items.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">Chưa có phiếu nhập nào.</p>
      )}
      <ul className="flex flex-col divide-y rounded-xl border">
        {items.map((r) => (
          <li key={r.id}>
            <Link to={`/stores/${storeId}/receipts/${r.id}`} className={rowClass}>
              <span className="flex min-w-0 flex-col">
                <span className="truncate font-medium">
                  {r.supplierName ?? 'Không ghi nhà cung cấp'}
                </span>
                <span className="text-muted-foreground text-sm">
                  {formatDateTime(r.receivedAt)}
                </span>
              </span>
              <span className="shrink-0">{formatMoney(r.total)}</span>
            </Link>
          </li>
        ))}
      </ul>
      <MoreButton
        show={pages.hasNextPage}
        pending={pages.isFetchingNextPage}
        onClick={() => {
          void pages.fetchNextPage()
        }}
      />
    </section>
  )
}

/** One receipt as recorded; receipts are never edited (UC-12). */
export function ReceiptPage() {
  const { storeId = '', receiptId = '' } = useParams()
  const receipt = useReceipt(storeId, receiptId)
  if (receipt.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (receipt.isError) return <p className="text-destructive p-4">{errorMessage(receipt.error)}</p>
  const r = receipt.data
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Phiếu nhập</h1>
      <p className="text-muted-foreground text-sm">
        {formatDateTime(r.receivedAt)} · {r.supplierName ?? 'Không ghi nhà cung cấp'} ·{' '}
        {paymentLabel[r.paymentMethod]}
      </p>
      {r.note && <p className="text-sm">{r.note}</p>}
      <ul className="flex flex-col divide-y rounded-xl border">
        {r.lines.map((l) => (
          <li key={l.lineNo} className="flex items-center justify-between gap-3 px-3 py-2">
            <span className="flex min-w-0 flex-col">
              <span className="truncate font-medium">{l.productName}</span>
              <span className="text-muted-foreground text-sm">
                {formatQuantity(l.quantity)} {l.unit} × {formatMoney(l.unitCost)}
              </span>
              {/* UC-13: each unit with its own cost. */}
              {l.serials?.map((u) => (
                <span key={u.serial} className="text-muted-foreground font-mono text-xs">
                  {u.serial} · {formatMoney(u.unitCost)}
                </span>
              ))}
            </span>
            <span className="shrink-0">{formatMoney(l.lineTotal)}</span>
          </li>
        ))}
      </ul>
      <p className="flex justify-between text-lg font-semibold">
        <span>Tổng</span>
        <span>{formatMoney(r.total)}</span>
      </p>
      <Button asChild variant="outline" className="h-11">
        <Link to={`/stores/${storeId}/stock`}>Về kho</Link>
      </Button>
    </section>
  )
}

/** UC-14: stock counts, newest first. */
export function CountsPage() {
  const { storeId = '' } = useParams()
  const pages = useCounts(storeId)
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Phiếu kiểm kê</h1>
      <FormError message={pages.isError ? errorMessage(pages.error) : undefined} />
      {pages.isSuccess && items.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">Chưa có phiếu kiểm kê nào.</p>
      )}
      <ul className="flex flex-col divide-y rounded-xl border">
        {items.map((c) => (
          <li key={c.id}>
            <Link to={`/stores/${storeId}/counts/${c.id}`} className={rowClass}>
              <span className="min-w-0 truncate font-medium">{c.reason}</span>
              <span className="text-muted-foreground shrink-0 text-sm">
                {formatDateTime(c.countedAt)}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <MoreButton
        show={pages.hasNextPage}
        pending={pages.isFetchingNextPage}
        onClick={() => {
          void pages.fetchNextPage()
        }}
      />
    </section>
  )
}

/** One confirmed count: stock at confirmation, counted, difference. */
export function CountDetailPage() {
  const { storeId = '', countId = '' } = useParams()
  const count = useCount(storeId, countId)
  if (count.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (count.isError) return <p className="text-destructive p-4">{errorMessage(count.error)}</p>
  const c = count.data
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Phiếu kiểm kê</h1>
      <p className="text-muted-foreground text-sm">
        {formatDateTime(c.countedAt)} · {c.reason}
      </p>
      <ul className="flex flex-col divide-y rounded-xl border">
        {c.lines.map((l) => {
          const delta = Number(l.delta)
          return (
            <li key={l.productId} className="flex items-center justify-between gap-3 px-3 py-2">
              <span className="flex min-w-0 flex-col">
                <span className="truncate font-medium">{l.productName}</span>
                <span className="text-muted-foreground text-sm">
                  Tồn {formatQuantity(l.systemQty)} · đếm {formatQuantity(l.countedQty)} {l.unit}
                </span>
              </span>
              <span className={`shrink-0 ${delta < 0 ? 'text-destructive' : ''}`}>
                {delta === 0
                  ? 'Khớp'
                  : `${delta > 0 ? '+' : '−'}${formatQuantity(String(Math.abs(delta)))}`}
              </span>
            </li>
          )
        })}
      </ul>
      <Button asChild variant="outline" className="h-11">
        <Link to={`/stores/${storeId}/stock`}>Về kho</Link>
      </Button>
    </section>
  )
}

function MoreButton(props: { show: boolean; pending: boolean; onClick: () => void }) {
  if (!props.show) return null
  return (
    <Button variant="outline" className="h-11" disabled={props.pending} onClick={props.onClick}>
      Xem thêm
    </Button>
  )
}
