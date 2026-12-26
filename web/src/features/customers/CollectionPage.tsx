import { CircleCheck } from 'lucide-react'
import { Link, useParams } from 'react-router'

import { Button } from '@/components/ui/button'
import { ReceiptActions } from '@/features/sales/ReceiptActions'
import { payLabel } from '@/features/sales/labels'
import { errorMessage } from '@/lib/api/client'
import { formatDateTime, formatMoney } from '@/lib/format/format'

import { useDebtCollection } from './api'
import { collectionReceipt } from './receipt'

/**
 * A debt collection's receipt (UC-24, M5 Q3): shown right after collecting
 * and from the link again, with In · Chia sẻ like a sales receipt.
 */
export function CollectionPage() {
  const { storeId = '', collectionId = '' } = useParams()
  const collection = useDebtCollection(storeId, collectionId)
  if (collection.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (collection.isError)
    return <p className="text-destructive p-4">{errorMessage(collection.error)}</p>
  const c = collection.data
  return (
    <section className="mx-auto flex w-full max-w-md flex-col items-center gap-4 p-6 text-center">
      <CircleCheck className="size-16 text-green-600" aria-hidden />
      <h1 className="text-xl font-semibold">Đã thu nợ · {c.customer.name}</h1>
      <p className="text-3xl font-bold">{formatMoney(c.amount)}</p>
      <p className="text-muted-foreground text-sm">
        {payLabel[c.method]}
        {c.accountName && ` · ${c.accountName}`} · {formatDateTime(c.createdAt)} · {c.collectorName}
      </p>
      <ul className="w-full divide-y rounded-xl border text-left">
        {c.allocations.map((a) => (
          <li key={a.orderId} className="flex justify-between gap-3 px-3 py-2">
            <span>Đơn {a.orderNumber}</span>
            <span className="font-medium">{formatMoney(a.amount)}</span>
          </li>
        ))}
      </ul>
      <p className="text-lg">
        Còn nợ <b>{formatMoney(c.debtAfter)}</b>
      </p>
      <ReceiptActions receipt={collectionReceipt(c)} showPaper />
      <Button asChild className="h-12 w-full text-base">
        <Link to={`/stores/${storeId}/customers/${c.customer.id}`}>Về trang khách</Link>
      </Button>
    </section>
  )
}
