import { Link } from 'react-router'

import { formatMoney } from '@/lib/format/format'

import { useSalesToday } from './api'

/**
 * Today's sales on the store's home page (Q6, Q18): the whole store for
 * managers and owners, the viewer's own orders for staff. A tap opens
 * today's orders.
 */
export function TodayCard({ storeId }: { storeId: string }) {
  const today = useSalesToday(storeId, true)
  const t = today.data
  return (
    <Link
      to={`/stores/${storeId}/orders`}
      className="flex min-h-24 flex-col gap-1 rounded-xl border p-4"
      aria-busy={today.isPending}
    >
      <span className="text-muted-foreground text-sm">
        {t?.scope === 'MINE' ? 'Đơn của tôi hôm nay' : 'Doanh thu hôm nay'}
      </span>
      <span className="text-2xl font-bold">{t ? formatMoney(t.revenue) : '…'}</span>
      {t && (
        <span className="text-muted-foreground text-sm">
          {t.orderCount} đơn
          {t.cancelledCount > 0 && ` · ${String(t.cancelledCount)} đơn hủy`}
        </span>
      )}
    </Link>
  )
}
