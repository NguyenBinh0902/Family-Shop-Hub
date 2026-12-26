import { HandCoins } from 'lucide-react'
import { Link } from 'react-router'

import { formatMoney } from '@/lib/format/format'

import { useDebtSummary } from './api'

/** "Khách đang nợ" on the store's home page (M5 Q5, Q15): a tap lists who owes. */
export function DebtCard({ storeId }: { storeId: string }) {
  const summary = useDebtSummary(storeId, true)
  const s = summary.data
  return (
    <Link
      to={`/stores/${storeId}/customers?owing=1`}
      className="flex min-h-14 items-center gap-3 rounded-xl border p-3"
      aria-busy={summary.isPending}
    >
      <HandCoins className="size-5" aria-hidden />
      <span className="flex flex-1 flex-col">
        <span className="text-muted-foreground text-sm">Khách đang nợ</span>
        <span className="font-semibold">
          {s ? `${formatMoney(s.total)} · ${String(s.customerCount)} khách` : '…'}
        </span>
      </span>
      <span aria-hidden>›</span>
    </Link>
  )
}
