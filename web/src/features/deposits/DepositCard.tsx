import { HandCoins } from 'lucide-react'
import { Link } from 'react-router'

import { formatMoney } from '@/lib/format/format'

import { useDepositSummary } from './api'

/** "Đang giữ cọc" on the store's home page (M6 plan Q2): a tap lists them. */
export function DepositCard({ storeId }: { storeId: string }) {
  const summary = useDepositSummary(storeId, true)
  const s = summary.data
  return (
    <Link
      to={`/stores/${storeId}/deposits`}
      className="flex min-h-14 items-center gap-3 rounded-xl border p-3"
      aria-busy={summary.isPending}
    >
      <HandCoins className="size-5" aria-hidden />
      <span className="flex flex-1 flex-col">
        <span className="text-muted-foreground text-sm">Đang giữ cọc</span>
        <span className="font-semibold">
          {s ? `${formatMoney(s.total)} · ${String(s.depositCount)} phiếu` : '…'}
        </span>
      </span>
      <span aria-hidden>›</span>
    </Link>
  )
}
