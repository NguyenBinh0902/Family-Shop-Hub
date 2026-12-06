import { Check, ChevronDown, LayoutGrid } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'

import { StoreDot } from '@/components/StoreDot'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from '@/components/ui/sheet'
import { allStores, isOwnerOf, type Me } from '@/features/auth/session'
import { lastStore, statusLabel, type StoreColor } from '@/lib/stores'

type Props = {
  me: Me
  current: { id: string; name: string; color: StoreColor } | undefined
  householdId: string | undefined
}

/**
 * The store switcher (UC-07): the current store's name and colour in the
 * header; tapping it slides a list up from the bottom, grouped by household,
 * with "Toàn hộ" first for owners. Hidden for someone with a single store.
 */
export function StoreSwitcher({ me, current, householdId }: Props) {
  const [open, setOpen] = useState(false)
  const owner = me.households.some((h) => isOwnerOf(me, h.id))
  const switchable = owner || allStores(me).length > 1
  const household = me.households.find((h) => h.id === householdId)

  const label = current ? (
    <>
      <StoreDot color={current.color} />
      <span className="truncate font-semibold">{current.name}</span>
    </>
  ) : (
    <span className="truncate font-semibold">
      {household ? `${household.name} · Toàn hộ` : 'FamilyShop Hub'}
    </span>
  )

  if (!switchable) {
    return <div className="flex min-w-0 items-center gap-2">{label}</div>
  }
  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger
        className="flex h-11 min-w-0 items-center gap-2 rounded-md px-1"
        aria-label="Chọn cửa hàng"
      >
        {label}
        <ChevronDown className="size-4 shrink-0" aria-hidden />
      </SheetTrigger>
      <SheetContent side="bottom" className="max-h-[85dvh] overflow-y-auto pb-6">
        <SheetHeader>
          <SheetTitle>Chọn cửa hàng</SheetTitle>
        </SheetHeader>
        <nav className="flex flex-col gap-4 px-4">
          {me.households.map((h) => (
            <section key={h.id} className="flex flex-col gap-1">
              {me.households.length > 1 && (
                <h3 className="text-muted-foreground text-sm">{h.name}</h3>
              )}
              {isOwnerOf(me, h.id) && (
                <SwitcherLink
                  to={`/households/${h.id}/overview`}
                  selected={!current && householdId === h.id}
                  onSelect={() => {
                    setOpen(false)
                  }}
                >
                  <LayoutGrid className="size-4" aria-hidden />
                  <span>Toàn hộ</span>
                </SwitcherLink>
              )}
              {h.stores.map((s) => (
                <SwitcherLink
                  key={s.id}
                  to={`/stores/${s.id}`}
                  selected={current?.id === s.id}
                  onSelect={() => {
                    lastStore.set(me.user.id, s.id)
                    setOpen(false)
                  }}
                >
                  <StoreDot color={s.color} />
                  <span className="truncate">{s.name}</span>
                  {s.status !== 'ACTIVE' && (
                    <span className="text-muted-foreground shrink-0 text-xs">
                      ({statusLabel[s.status]})
                    </span>
                  )}
                </SwitcherLink>
              ))}
            </section>
          ))}
        </nav>
      </SheetContent>
    </Sheet>
  )
}

function SwitcherLink(props: {
  to: string
  selected: boolean
  onSelect: () => void
  children: React.ReactNode
}) {
  return (
    <Link
      to={props.to}
      onClick={props.onSelect}
      aria-current={props.selected ? 'page' : undefined}
      className="hover:bg-muted flex min-h-11 items-center gap-3 rounded-md px-2"
    >
      {props.children}
      {props.selected && <Check className="ml-auto size-4 shrink-0" aria-label="Đang chọn" />}
    </Link>
  )
}
