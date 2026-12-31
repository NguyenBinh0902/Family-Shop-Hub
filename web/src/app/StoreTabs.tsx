import { Boxes, House, Package, ShoppingCart } from 'lucide-react'
import { Link, useLocation } from 'react-router'

import type { Store } from '@/features/stores/api'
import { can } from '@/lib/permissions'

/**
 * The store's bottom tab bar (M3 layout decision): one-handed, always in
 * reach. Tabs follow the store's capabilities and the person's role, never
 * the store type code. Bán hàng is second, the orders behind it (M4 layout
 * decision).
 */
export function StoreTabs({ store }: { store: Store }) {
  const base = `/stores/${store.id}`
  // Customers, debt collections and the cash book open from the home page (M5 Q5).
  const tabs = [
    {
      to: base,
      label: 'Trang chủ',
      icon: House,
      paths: ['customers', 'debt-collections', 'cashbook', 'deposits', 'warranty'],
    },
  ]
  if (store.capabilities.includes('core.pos') && can(store.role, 'sale.create')) {
    // M7 Q2: with tables, selling starts from them; the till is "Bán mang về".
    const tables = store.capabilities.includes('fnb.table')
    tabs.push({
      to: tables ? `${base}/tables` : `${base}/pos`,
      label: 'Bán hàng',
      icon: ShoppingCart,
      paths: ['pos', 'orders', 'tables', 'open-orders'],
    })
  }
  tabs.push({
    to: `${base}/products`,
    label: 'Sản phẩm',
    icon: Package,
    paths: ['products', 'categories'],
  })
  const stock =
    store.capabilities.includes('inv.quantity') || store.capabilities.includes('inv.serial')
  if (stock && can(store.role, 'stock.view')) {
    tabs.push({
      to: `${base}/stock`,
      label: 'Kho',
      icon: Boxes,
      paths: ['stock', 'receipts', 'counts'],
    })
  }
  // The screens behind a tab light it too: a receipt belongs to Kho.
  const section =
    useLocation()
      .pathname.slice(base.length + 1)
      .split('/')[0] ?? ''
  const active =
    tabs.find((t) => t.paths.includes(section)) ?? (section === '' ? tabs[0] : undefined)
  return (
    <nav
      aria-label="Chức năng cửa hàng"
      className="bg-background fixed inset-x-0 bottom-0 z-40 flex border-t pb-[env(safe-area-inset-bottom)]"
    >
      {tabs.map((t) => (
        <Link
          key={t.to}
          to={t.to}
          aria-current={t === active ? 'page' : undefined}
          className={`flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 text-xs ${
            t === active ? 'text-primary font-semibold' : 'text-muted-foreground'
          }`}
        >
          <t.icon className="size-5" aria-hidden />
          {t.label}
        </Link>
      ))}
    </nav>
  )
}
