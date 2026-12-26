import { Pencil, Phone } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router'

import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useMe } from '@/features/auth/session'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { formatDate, formatMoney } from '@/lib/format/format'
import { can } from '@/lib/permissions'

import { useCustomer, useCustomerHousehold, useCustomerOrders, useUpdateCustomer } from './api'
import { CollectSheet } from './CollectSheet'
import { CustomerForm } from './CustomerForm'

const rowClass = 'flex min-h-14 items-center justify-between gap-3 px-3 py-2'

/**
 * A customer (UC-23, Q8): who they are, what they bought and owe at this
 * store, the open debts oldest first and their orders here; owners see
 * every store of the household too (BR-21). "Thu nợ" collects (UC-24).
 */
export function CustomerPage() {
  const { storeId = '', customerId = '' } = useParams()
  const me = useMe().data
  const store = useStore(storeId)
  const detail = useCustomer(storeId, customerId)
  const owner = !!store.data && can(store.data.role, 'customer.history.household')
  const household = useCustomerHousehold(store.data?.householdId ?? '', customerId, owner)
  const [editing, setEditing] = useState(false)
  const [collecting, setCollecting] = useState(false)
  const update = useUpdateCustomer(storeId, customerId)

  if (detail.isPending || store.isPending)
    return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (detail.isError) return <p className="text-destructive p-4">{errorMessage(detail.error)}</p>
  if (store.isError) return <p className="text-destructive p-4">{errorMessage(store.error)}</p>
  const { customer: c, store: here, openDebts } = detail.data
  const canCollect =
    here.debt > 0 && store.data.status === 'ACTIVE' && can(store.data.role, 'debt.collect')

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <h1 className="text-xl font-semibold">{c.name}</h1>
          {c.phone ? (
            <a href={`tel:${c.phone}`} className="text-primary flex min-h-11 items-center gap-1">
              <Phone className="size-4" aria-hidden /> {c.phone}
            </a>
          ) : (
            <p className="text-muted-foreground text-sm">Không có số điện thoại</p>
          )}
          {c.note && <p className="text-muted-foreground text-sm">{c.note}</p>}
        </div>
        <Button
          variant="outline"
          className="h-11"
          onClick={() => {
            setEditing(true)
          }}
        >
          <Pencil aria-hidden /> Sửa
        </Button>
      </div>

      <div className="flex flex-col gap-2 rounded-xl border p-4">
        <h2 className="text-muted-foreground text-sm">Tại cửa hàng này</h2>
        <dl className="grid grid-cols-2 gap-2">
          <div>
            <dt className="text-muted-foreground text-sm">Đã mua ({here.orderCount} đơn)</dt>
            <dd className="text-lg font-semibold">{formatMoney(here.totalBought)}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground text-sm">Còn nợ</dt>
            <dd className={`text-lg font-semibold ${here.debt > 0 ? 'text-destructive' : ''}`}>
              {formatMoney(here.debt)}
            </dd>
          </div>
        </dl>
        {canCollect && (
          <Button
            className="h-12 text-base"
            onClick={() => {
              setCollecting(true)
            }}
          >
            Thu nợ
          </Button>
        )}
      </div>

      {openDebts.length > 0 && (
        <div className="flex flex-col gap-2">
          <h2 className="font-semibold">Các khoản nợ</h2>
          <ul className="flex flex-col divide-y rounded-xl border">
            {openDebts.map((d) => (
              <li key={d.id} className={rowClass}>
                <span className="flex flex-col">
                  <span className="font-medium">Đơn {d.orderNumber}</span>
                  <span className="text-muted-foreground text-sm">{formatDate(d.createdAt)}</span>
                </span>
                <span className="flex flex-col items-end">
                  <span className="text-destructive font-semibold">{formatMoney(d.remaining)}</span>
                  {d.remaining !== d.original && (
                    <span className="text-muted-foreground text-xs">
                      trên {formatMoney(d.original)}
                    </span>
                  )}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {owner && household.data && household.data.stores.length > 0 && (
        <div className="flex flex-col gap-2">
          <h2 className="font-semibold">Toàn hộ</h2>
          <ul className="flex flex-col divide-y rounded-xl border">
            {household.data.stores.map((s) => (
              <li key={s.storeId} className={rowClass}>
                <span className="flex min-w-0 flex-col">
                  <span className="font-medium">
                    {s.storeName}
                    {s.closed && <span className="text-muted-foreground text-xs"> · đã đóng</span>}
                  </span>
                  <span className="text-muted-foreground text-sm">
                    Đã mua {formatMoney(s.totalBought)} · {s.orderCount} đơn
                  </span>
                </span>
                {s.debt > 0 && (
                  <span className="text-destructive font-semibold">{formatMoney(s.debt)}</span>
                )}
              </li>
            ))}
            <li className={`${rowClass} font-semibold`}>
              <span>Cộng: đã mua {formatMoney(household.data.totalBought)}</span>
              <span className={household.data.debt > 0 ? 'text-destructive' : ''}>
                Nợ {formatMoney(household.data.debt)}
              </span>
            </li>
          </ul>
        </div>
      )}

      <CustomerOrders
        storeId={storeId}
        customerId={customerId}
        // Q8: staff see every order of the customer, open only their own.
        canOpen={(createdBy) => store.data.role !== 'STAFF' || createdBy === me?.user.id}
      />

      <Sheet
        open={editing}
        onOpenChange={(open) => {
          setEditing(open)
          update.reset()
        }}
      >
        <SheetContent side="bottom">
          <SheetHeader>
            <SheetTitle>Sửa thông tin khách</SheetTitle>
          </SheetHeader>
          <div className="px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
            <CustomerForm
              key={c.id + c.name + (c.phone ?? '') + c.note}
              initial={{ name: c.name, phone: c.phone, note: c.note }}
              submitLabel="Lưu"
              pending={update.isPending}
              error={update.error}
              onSubmit={(body) => {
                update.mutate(body, {
                  onSuccess: () => {
                    setEditing(false)
                  },
                })
              }}
            />
          </div>
        </SheetContent>
      </Sheet>
      {canCollect && (
        <CollectSheet
          storeId={storeId}
          customer={c}
          debt={here.debt}
          open={collecting}
          onOpenChange={setCollecting}
        />
      )}
    </section>
  )
}

function CustomerOrders(props: {
  storeId: string
  customerId: string
  canOpen: (createdBy: string) => boolean
}) {
  const pages = useCustomerOrders(props.storeId, props.customerId)
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  if (pages.isError) return <p className="text-destructive">{errorMessage(pages.error)}</p>
  if (items.length === 0) return null
  return (
    <div className="flex flex-col gap-2">
      <h2 className="font-semibold">Đơn đã mua</h2>
      <ul className="flex flex-col divide-y rounded-xl border">
        {items.map((o) => {
          const body = (
            <>
              <span className="flex min-w-0 flex-col">
                <span className="font-medium">
                  {o.number} · {formatDate(o.completedAt ?? o.createdAt)}
                </span>
                <span className="text-muted-foreground truncate text-sm">{o.sellerName}</span>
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
            </>
          )
          return (
            <li key={o.id}>
              {props.canOpen(o.createdBy) ? (
                <Link
                  to={`/stores/${props.storeId}/orders/${o.id}`}
                  className={`${rowClass} hover:bg-muted`}
                >
                  {body}
                </Link>
              ) : (
                <div className={rowClass}>{body}</div>
              )}
            </li>
          )
        })}
      </ul>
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
    </div>
  )
}
