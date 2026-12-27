import { Menu } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'

import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from '@/components/ui/sheet'
import { isOwnerOf, type Me } from '@/features/auth/session'
import type { Store } from '@/features/stores/api'
import { can } from '@/lib/permissions'

type Props = {
  me: Me
  householdId: string | undefined
  store: Store | undefined
  onLogout: () => void
}

/** The ☰ menu: what the user may do from here, by role (roles-permissions.md). */
export function AppMenu({ me, householdId, store, onLogout }: Props) {
  const [open, setOpen] = useState(false)
  const owner = householdId !== undefined && isOwnerOf(me, householdId)
  const links: { to: string; label: string }[] = []
  // The store's own screens first (M5 Q5).
  if (store?.capabilities.includes('core.customer') && can(store.role, 'customer.view')) {
    links.push({ to: `/stores/${store.id}/customers`, label: 'Khách hàng' })
  }
  // M6 plan Q2.
  if (store?.capabilities.includes('serial.deposit') && can(store.role, 'deposit.create')) {
    links.push({ to: `/stores/${store.id}/deposits`, label: 'Phiếu cọc' })
  }
  if (store?.capabilities.includes('serial.warranty') && can(store.role, 'stock.view')) {
    links.push({ to: `/stores/${store.id}/warranty`, label: 'Tra bảo hành' })
  }
  if (store?.capabilities.includes('core.cashbook') && can(store.role, 'cash.entry')) {
    links.push({ to: `/stores/${store.id}/cashbook`, label: 'Sổ thu chi' })
  }
  if (owner) {
    if (store) links.push({ to: `/stores/${store.id}/settings`, label: 'Cài đặt cửa hàng' })
    links.push(
      { to: `/households/${householdId}/overview`, label: 'Toàn hộ' },
      { to: `/households/${householdId}/stores/new`, label: 'Thêm cửa hàng' },
      { to: `/households/${householdId}/members`, label: 'Thành viên' },
      { to: `/households/${householdId}/entities`, label: 'Chủ thể kinh doanh' },
    )
  }
  if (me.households.length > 1) links.push({ to: '/households', label: 'Đổi hộ' })

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button variant="ghost" className="size-11" aria-label="Menu">
          <Menu className="size-5" aria-hidden />
        </Button>
      </SheetTrigger>
      <SheetContent side="right">
        <SheetHeader>
          <SheetTitle>{me.user.displayName}</SheetTitle>
        </SheetHeader>
        <nav className="flex flex-col px-2">
          {links.map((l) => (
            <Link
              key={l.to}
              to={l.to}
              className="hover:bg-muted flex min-h-11 items-center rounded-md px-2"
              onClick={() => {
                setOpen(false)
              }}
            >
              {l.label}
            </Link>
          ))}
          <button
            type="button"
            className="hover:bg-muted text-destructive flex min-h-11 items-center rounded-md px-2 text-left"
            onClick={() => {
              setOpen(false)
              onLogout()
            }}
          >
            Đăng xuất
          </button>
        </nav>
      </SheetContent>
    </Sheet>
  )
}
