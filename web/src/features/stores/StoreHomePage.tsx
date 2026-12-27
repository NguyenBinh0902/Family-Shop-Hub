import { BookOpen, ShieldCheck, TriangleAlert } from 'lucide-react'
import { Link, useParams } from 'react-router'

import { StoreDot } from '@/components/StoreDot'
import { Button } from '@/components/ui/button'
import { errorMessage } from '@/lib/api/client'
import { roleLabel } from '@/lib/roles'
import { StoreTypeIcon } from '@/components/StoreTypeIcon'
import { can } from '@/lib/permissions'
import { statusLabel } from '@/lib/stores'
import { useStockSummary } from '@/features/inventory/api'
import { DebtCard } from '@/features/customers/DebtCard'
import { DepositCard } from '@/features/deposits/DepositCard'
import { TodayCard } from '@/features/sales/TodayCard'

import { useStore } from './api'

/**
 * A store's home page: today's sales (Q6), who owes and the cash book
 * (M5 Q5), and the low-stock card.
 */
export function StoreHomePage() {
  const { storeId = '' } = useParams()
  const store = useStore(storeId)
  const tracksStock =
    !!store.data &&
    store.data.capabilities.includes('inv.quantity') &&
    can(store.data.role, 'stock.view')
  const summary = useStockSummary(storeId, tracksStock)
  if (store.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (store.isError) return <p className="text-destructive p-4">{errorMessage(store.error)}</p>
  const s = store.data
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <div className="flex items-center gap-3">
        <StoreDot color={s.color} className="size-4" />
        <h1 className="text-xl font-semibold">{s.name}</h1>
      </div>
      <p className="text-muted-foreground flex items-center gap-2 text-sm">
        <StoreTypeIcon name={s.storeType.icon} className="size-4" />
        {s.storeType.name} · {roleLabel[s.role]}
      </p>
      {s.status !== 'ACTIVE' && (
        <p className="rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950">
          {statusLabel[s.status]}: cửa hàng chỉ xem được, không bán hay nhập hàng.
        </p>
      )}
      {s.capabilities.includes('core.pos') && can(s.role, 'sale.create') && (
        <TodayCard storeId={s.id} />
      )}
      {s.capabilities.includes('core.customer') && can(s.role, 'customer.history.store') && (
        <DebtCard storeId={s.id} />
      )}
      {s.capabilities.includes('serial.deposit') && can(s.role, 'deposit.create') && (
        <DepositCard storeId={s.id} />
      )}
      {(summary.data?.lowStockCount ?? 0) > 0 && (
        // UC-15: the way in to restocking.
        <Link
          to={`/stores/${s.id}/stock?filter=low`}
          className="text-destructive border-destructive/40 flex min-h-14 items-center gap-3 rounded-xl border p-3 font-medium"
        >
          <TriangleAlert className="size-5" aria-hidden />
          <span className="flex-1">{summary.data?.lowStockCount} sản phẩm sắp hết</span>
          <span aria-hidden>›</span>
        </Link>
      )}
      {s.capabilities.includes('serial.warranty') && can(s.role, 'stock.view') && (
        // M6 plan Q2.
        <Button asChild variant="outline" className="h-11 justify-start text-base">
          <Link to={`/stores/${s.id}/warranty`}>
            <ShieldCheck aria-hidden /> Tra bảo hành
          </Link>
        </Button>
      )}
      {s.capabilities.includes('core.cashbook') && can(s.role, 'cash.entry') && (
        // M5 Q5: managers and owners.
        <Button asChild variant="outline" className="h-11 justify-start text-base">
          <Link to={`/stores/${s.id}/cashbook`}>
            <BookOpen aria-hidden /> Sổ thu chi
          </Link>
        </Button>
      )}
      {s.role === 'OWNER' && (
        <Button asChild variant="outline" className="h-11 justify-start text-base">
          <Link to={`/stores/${s.id}/settings`}>Cài đặt cửa hàng</Link>
        </Button>
      )}
    </section>
  )
}
