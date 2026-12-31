import { ArrowDown, ArrowUp, ListOrdered, Pencil, ShoppingBag } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { FormError } from '@/components/form/FormError'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { formatMoney, formatTime } from '@/lib/format/format'
import { can } from '@/lib/permissions'
import { statusLabel } from '@/lib/stores'

import { useCreateTable, useOpenOrders, useTables, useUpdateTable, type DiningTable } from './api'

/**
 * The tables (UC-17, M7 Q2): what the Bán hàng tab opens in a store with
 * tables. Each table is empty, or shows what its order comes to and when it
 * was opened. Orders split off a table wait under "Đơn chờ thanh toán"
 * (Q4); "Bán mang về" is the till as before.
 */
export function TablesPage() {
  const { storeId = '' } = useParams()
  const store = useStore(storeId)
  const tables = useTables(storeId)
  const open = useOpenOrders(storeId)

  if (store.isPending || tables.isPending)
    return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (store.isError) return <p className="text-destructive p-4">{errorMessage(store.error)}</p>
  if (tables.isError) return <p className="text-destructive p-4">{errorMessage(tables.error)}</p>
  const manages = can(store.data.role, 'catalog.manage')
  const waiting = (open.data ?? []).filter((o) => !o.tableId)
  const base = `/stores/${storeId}`

  return (
    <section className="mx-auto flex w-full max-w-3xl flex-col gap-4 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-xl font-semibold">Bàn</h1>
        <div className="flex gap-2">
          <Button asChild variant="outline" className="h-11">
            <Link to={`${base}/pos`}>
              <ShoppingBag aria-hidden /> Bán mang về
            </Link>
          </Button>
          <Button asChild variant="outline" className="h-11" aria-label="Đơn hôm nay">
            <Link to={`${base}/orders`}>
              <ListOrdered aria-hidden />
            </Link>
          </Button>
        </div>
      </div>
      {store.data.status !== 'ACTIVE' && (
        <p className="rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950">
          {statusLabel[store.data.status]}: cửa hàng không bán được.
        </p>
      )}
      {waiting.length > 0 && (
        <div className="flex flex-col gap-2">
          <h2 className="font-medium">Đơn chờ thanh toán</h2>
          <ul className="flex flex-col gap-2">
            {waiting.map((o) => (
              <li key={o.id}>
                <Link
                  to={`${base}/open-orders/${o.id}`}
                  className="flex min-h-14 items-center justify-between gap-2 rounded-xl border border-amber-300 bg-amber-50 px-4 py-2 dark:bg-amber-950"
                >
                  <span>
                    Tách lúc {formatTime(o.createdAt)} · {String(o.lineCount)} món
                  </span>
                  <span className="font-semibold">{formatMoney(o.total)}</span>
                </Link>
              </li>
            ))}
          </ul>
        </div>
      )}
      <ul className="grid grid-cols-2 gap-2 sm:grid-cols-3" aria-label="Các bàn">
        {tables.data.map((t) => (
          <li key={t.id}>
            <Link
              to={`${base}/tables/${t.id}`}
              className={`flex min-h-24 flex-col justify-between rounded-xl border p-3 ${
                t.openOrder ? 'border-primary bg-primary/5' : ''
              }`}
            >
              <span className="font-semibold">{t.name}</span>
              {t.openOrder ? (
                <span className="flex flex-col text-sm">
                  <span className="font-semibold">{formatMoney(t.openOrder.total)}</span>
                  <span className="text-muted-foreground">
                    từ {formatTime(t.openOrder.openedAt)}
                  </span>
                </span>
              ) : (
                <span className="text-muted-foreground text-sm">Trống</span>
              )}
            </Link>
          </li>
        ))}
        {tables.data.length === 0 && (
          <li className="text-muted-foreground col-span-full">
            Chưa có bàn nào.{manages ? ' Bấm "Sửa bàn" để thêm.' : ' Nhờ quản lý thêm bàn.'}
          </li>
        )}
      </ul>
      {manages && (
        <Button asChild variant="outline" className="h-11 self-start">
          <Link to={`${base}/tables/edit`}>
            <Pencil aria-hidden /> Sửa bàn
          </Link>
        </Button>
      )}
    </section>
  )
}

/**
 * "Sửa bàn" (M7 Q10): add, rename, order, stop using. A table with an
 * open order cannot be stopped; the server says so (TABLE_BUSY).
 */
export function TablesEditPage() {
  const { storeId = '' } = useParams()
  const tables = useTables(storeId, true)
  const create = useCreateTable(storeId)
  const update = useUpdateTable(storeId)
  const [name, setName] = useState('')

  if (tables.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (tables.isError) return <p className="text-destructive p-4">{errorMessage(tables.error)}</p>
  const active = tables.data.filter((t) => t.status === 'ACTIVE')
  const archived = tables.data.filter((t) => t.status !== 'ACTIVE')

  function swap(a: DiningTable, b: DiningTable) {
    update.mutate({ tableId: a.id, patch: { sortOrder: b.sortOrder } })
    update.mutate({ tableId: b.id, patch: { sortOrder: a.sortOrder } })
  }

  return (
    <section className="mx-auto flex w-full max-w-xl flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">Sửa bàn</h1>
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          if (!name.trim()) return
          create.mutate(name.trim(), {
            onSuccess: () => {
              setName('')
            },
          })
        }}
      >
        <Input
          aria-label="Tên bàn mới"
          placeholder="Ví dụ Bàn 1"
          className="h-11 min-w-0 flex-1 text-base"
          maxLength={30}
          value={name}
          onChange={(e) => {
            setName(e.target.value)
          }}
        />
        <Button type="submit" className="h-11" disabled={create.isPending}>
          Thêm bàn
        </Button>
      </form>
      <FormError
        message={
          create.error || update.error ? errorMessage(create.error ?? update.error) : undefined
        }
      />
      <ul className="flex flex-col gap-2">
        {active.map((t, i) => (
          <TableRow
            key={`${t.id}:${t.name}`}
            table={t}
            onRename={(n) => {
              update.mutate({ tableId: t.id, patch: { name: n } })
            }}
            onArchive={() => {
              update.mutate({ tableId: t.id, patch: { archived: true } })
            }}
            onUp={
              i > 0
                ? () => {
                    swap(t, active[i - 1])
                  }
                : undefined
            }
            onDown={
              i < active.length - 1
                ? () => {
                    swap(t, active[i + 1])
                  }
                : undefined
            }
          />
        ))}
      </ul>
      {archived.length > 0 && (
        <>
          <h2 className="font-medium">Đã ngưng dùng</h2>
          <ul className="flex flex-col gap-2">
            {archived.map((t) => (
              <li key={t.id} className="flex min-h-11 items-center justify-between gap-2">
                <span className="text-muted-foreground">{t.name}</span>
                <Button
                  variant="outline"
                  className="h-11"
                  onClick={() => {
                    update.mutate({ tableId: t.id, patch: { archived: false } })
                  }}
                >
                  Dùng lại
                </Button>
              </li>
            ))}
          </ul>
        </>
      )}
      <Button asChild variant="outline" className="h-11">
        <Link to={`/stores/${storeId}/tables`}>Về màn bàn</Link>
      </Button>
    </section>
  )
}

function TableRow(props: {
  table: DiningTable
  onRename: (name: string) => void
  onArchive: () => void
  onUp?: () => void
  onDown?: () => void
}) {
  const t = props.table
  const [name, setName] = useState(t.name)
  const changed = name.trim() !== '' && name.trim() !== t.name
  return (
    <li className="flex items-center gap-1 rounded-xl border p-2">
      <Input
        aria-label={`Tên ${t.name}`}
        className="h-11 min-w-0 flex-1 text-base"
        maxLength={30}
        value={name}
        onChange={(e) => {
          setName(e.target.value)
        }}
      />
      {changed ? (
        <Button
          className="h-11"
          onClick={() => {
            props.onRename(name.trim())
          }}
        >
          Lưu
        </Button>
      ) : (
        <>
          <Button
            variant="ghost"
            className="size-11"
            aria-label={`Đưa ${t.name} lên`}
            disabled={!props.onUp}
            onClick={props.onUp}
          >
            <ArrowUp aria-hidden />
          </Button>
          <Button
            variant="ghost"
            className="size-11"
            aria-label={`Đưa ${t.name} xuống`}
            disabled={!props.onDown}
            onClick={props.onDown}
          >
            <ArrowDown aria-hidden />
          </Button>
          <Button variant="ghost" className="h-11 px-2" onClick={props.onArchive}>
            Ngưng
          </Button>
        </>
      )}
    </li>
  )
}
