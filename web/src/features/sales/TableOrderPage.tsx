import { useQueryClient } from '@tanstack/react-query'
import { ChevronLeft, Ellipsis } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useStore } from '@/features/stores/api'
import { ApiError, errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { uuidv7 } from '@/lib/id'
import { formatQuantity, parseQuantityInput } from '@/lib/quantity'

import {
  useOpenOrder,
  useOpenOrderActions,
  usePosCatalog,
  useTables,
  type DiningTable,
  type OpenOrder,
  type OpenOrderLineInput,
  type Order,
  type PosProduct,
} from './api'
import { addOne, reprice, subtotal, type CartLine } from './cart'
import { CheckoutSheet } from './CheckoutSheet'
import { OptionSheet } from './OptionSheet'
import { CartList, Menu, SoldView } from './PosParts'
import { optionText } from './receipt'

/** An order's lines as the cart shows them; each keeps its line number. */
function fromServer(o: OpenOrder): CartLine[] {
  return o.lines.map((l) => ({
    productId: l.productId,
    name: l.productName,
    unit: l.unit,
    unitPrice: l.unitPrice,
    quantity: l.quantity,
    lineNo: l.lineNo,
    ...(l.options.length
      ? {
          options: l.options.map((o) => ({
            optionId: o.optionId,
            name: o.name,
            priceDelta: o.priceDelta,
          })),
        }
      : {}),
  }))
}

/** A saved line sends its number and keeps its price; a new one is priced like the till (M7 Q11). */
function toInput(l: CartLine): OpenOrderLineInput {
  return {
    productId: l.productId,
    quantity: l.quantity,
    unitPrice: l.unitPrice,
    ...(l.lineNo !== undefined ? { lineNo: l.lineNo } : {}),
    ...(l.options ? { optionIds: l.options.map((o) => o.optionId) } : {}),
  }
}

/** A table, or an order split off one: each gets its own page state. */
export function TableOrderRoute() {
  const { tableId, orderId } = useParams()
  return <TableOrderPage key={tableId ?? orderId} />
}

type Panel = 'actions' | 'move' | 'merge' | 'split'

/**
 * A table's order (UC-17, M7 plan §6): the menu as at the till, the cart
 * from the server. Dishes added stay on this phone until "Lưu đơn"; then
 * the order is open on the server, stock untouched (BR-35). "Thanh toán"
 * saves first and pays with the till's payment sheet. ⋯ moves, merges,
 * splits or deletes the order. Each change carries the version read; a
 * change made meanwhile on another phone answers 409, and the order is
 * loaded again.
 */
function TableOrderPage() {
  const { storeId = '', tableId, orderId: routeOrderId } = useParams()
  const base = `/stores/${storeId}`
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [params] = useSearchParams()
  const store = useStore(storeId)
  const catalog = usePosCatalog(storeId)
  const tables = useTables(storeId)
  const actions = useOpenOrderActions(storeId)
  const table = tables.data?.find((t) => t.id === tableId)
  const [createdId, setCreatedId] = useState<string>()
  const orderId = routeOrderId ?? createdId ?? table?.openOrder?.id
  const order = useOpenOrder(storeId, orderId)
  // Dishes changed on this phone and not saved yet, with the version they
  // start from: a reload meanwhile must not slip a newer version under
  // them, or saving would drop what another phone added (BR-35).
  const [draft, setDraftState] = useState<{ lines: CartLine[]; version?: number }>()
  const [newId, setNewId] = useState(uuidv7)
  const [notice, setNotice] = useState<string>()
  const [error, setError] = useState<unknown>()
  const [q, setQ] = useState('')
  const [optionsOf, setOptionsOf] = useState<PosProduct>()
  const [cartOpen, setCartOpen] = useState(false)
  // From "Thanh toán riêng" (M7 Q4) the payment opens at once.
  const [paying, setPaying] = useState(params.get('pay') === '1')
  const [round, setRound] = useState(0)
  const [panel, setPanel] = useState<Panel>()
  const [sold, setSold] = useState<Order>()

  if (store.isPending || catalog.isPending || tables.isPending || (orderId && order.isPending))
    return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (store.isError) return <p className="text-destructive p-4">{errorMessage(store.error)}</p>
  if (catalog.isError) return <p className="text-destructive p-4">{errorMessage(catalog.error)}</p>
  if (sold) {
    return (
      <SoldView
        order={sold}
        storeId={storeId}
        nextLabel="Về màn bàn"
        onNext={() => {
          void navigate(`${base}/tables`)
        }}
      />
    )
  }
  if (orderId && order.isError) {
    return (
      <section className="flex flex-col gap-3 p-4">
        <p className="text-destructive">
          {order.error instanceof ApiError && order.error.code === 'OPEN_ORDER_NOT_FOUND'
            ? 'Đơn này không còn: đã thanh toán hoặc bị xóa ở máy khác.'
            : errorMessage(order.error)}
        </p>
        <Button asChild variant="outline" className="h-11">
          <Link to={`${base}/tables`}>Về màn bàn</Link>
        </Button>
      </section>
    )
  }
  if (tableId && !table) return <p className="text-destructive p-4">Không tìm thấy bàn.</p>

  const c = catalog.data
  const saved = order.data
  const readOnly = store.data.status !== 'ACTIVE'
  const lines = draft?.lines ?? (saved ? fromServer(saved) : [])
  const total = subtotal(lines)
  const title = table?.name ?? saved?.tableName ?? 'Đơn chờ thanh toán'
  const busy =
    actions.create.isPending ||
    actions.update.isPending ||
    actions.move.isPending ||
    actions.merge.isPending ||
    actions.split.isPending ||
    actions.remove.isPending

  function setDraft(next: CartLine[] | undefined, version = draft?.version ?? saved?.version) {
    setDraftState(next && { lines: next, version })
  }

  function edit(next: CartLine[]) {
    setDraft(next)
    setNotice(undefined)
  }

  function keep(o: OpenOrder) {
    queryClient.setQueryData(['stores', storeId, 'open-orders', 'one', o.id], o)
  }

  // What every refused change does: 409 loads the order again (BR-35),
  // a price changed takes the new prices (Q1), the rest is shown.
  function refused(err: unknown) {
    if (err instanceof ApiError && err.code === 'VERSION_CONFLICT') {
      setDraft(undefined)
      setPanel(undefined)
      setPaying(false)
      setError(undefined)
      setNotice('Đơn vừa được sửa ở máy khác: đã tải lại, xem rồi sửa tiếp.')
      void order.refetch()
      return
    }
    if (err instanceof ApiError && err.code === 'PRICE_CHANGED') {
      void catalog.refetch().then((r) => {
        if (r.data) {
          const products = r.data.products
          setDraftState((cur) => cur && { ...cur, lines: reprice(cur.lines, products) })
        }
      })
    }
    setError(err)
  }

  /** Saves the dishes, if changed; the order as saved, or undefined if it was not. */
  async function save(): Promise<OpenOrder | undefined> {
    if (!draft) return saved
    setError(undefined)
    const input = draft.lines.map(toInput)
    try {
      if (!saved || draft.version === undefined) {
        const made = await actions.create.mutateAsync({
          id: newId,
          tableId: tableId ?? '',
          lines: input,
        })
        setNewId(uuidv7())
        keep(made)
        setCreatedId(made.id)
        if (made.id !== newId) {
          // Another phone opened this table first (M7 Q11): its order
          // stays, this phone's dishes go on it, still to be saved.
          setDraft(
            [...fromServer(made), ...draft.lines.filter((l) => l.lineNo === undefined)],
            made.version,
          )
          setNotice('Bàn này vừa được mở ở máy khác. Món của máy này đã thêm vào, bấm "Lưu đơn".')
          return undefined
        }
        setDraft(undefined)
        return made
      }
      const next = await actions.update.mutateAsync({
        orderId: saved.id,
        body: {
          version: draft.version,
          lines: input,
          note: saved.note,
          ...(saved.customerId ? { customerId: saved.customerId } : {}),
        },
      })
      keep(next)
      setDraft(undefined)
      return next
    } catch (err) {
      refused(err)
      return undefined
    }
  }

  async function pay() {
    const o = await save()
    if (o) setPaying(true)
  }

  const bar = (
    <div className="flex gap-2">
      <Button
        variant="outline"
        className="h-12 flex-1 text-base"
        disabled={!draft || busy || readOnly}
        onClick={() => {
          void save().then((o) => {
            if (o) setNotice('Đã lưu đơn.')
          })
        }}
      >
        Lưu đơn
      </Button>
      <Button
        className="h-12 flex-1 text-base"
        disabled={lines.length === 0 || busy || readOnly}
        onClick={() => void pay()}
      >
        Thanh toán
      </Button>
    </div>
  )
  const cart = <CartList lines={lines} error={error} onChange={edit} />

  return (
    <div className="mx-auto w-full max-w-5xl lg:grid lg:grid-cols-[1fr_22rem] lg:gap-4 lg:p-4">
      <section className="flex flex-col gap-3 p-4 pb-40 lg:p-0">
        <div className="flex items-center justify-between gap-2">
          <Button asChild variant="ghost" className="h-11 px-2" aria-label="Về màn bàn">
            <Link to={`${base}/tables`}>
              <ChevronLeft aria-hidden />
            </Link>
          </Button>
          <h1 className="min-w-0 flex-1 truncate text-xl font-semibold">{title}</h1>
          <Button
            variant="outline"
            className="size-11"
            aria-label="Thao tác với đơn"
            disabled={!saved || readOnly}
            onClick={() => {
              setPanel('actions')
            }}
          >
            <Ellipsis aria-hidden />
          </Button>
        </div>
        {notice && (
          <p role="status" className="rounded-xl border p-3 text-sm">
            {notice}
          </p>
        )}
        <FormError message={formError(error)} />
        <Menu
          catalog={c}
          lines={lines}
          disabled={readOnly}
          q={q}
          onSearch={setQ}
          onTap={(p) => {
            if (p.stockTracking === 'SERIAL') return
            if (p.optionGroups.length > 0) setOptionsOf(p)
            else edit(addOne(lines, p))
          }}
        />
      </section>

      <aside className="hidden lg:sticky lg:top-4 lg:flex lg:max-h-[calc(100dvh-6rem)] lg:flex-col lg:gap-3 lg:rounded-xl lg:border lg:p-3">
        <h2 className="font-semibold">
          Món của bàn · {formatMoney(total)}
          {draft && <span className="text-muted-foreground font-normal"> · chưa lưu</span>}
        </h2>
        <div className="flex-1 overflow-y-auto">{cart}</div>
        {bar}
      </aside>

      <div className="bg-background fixed inset-x-0 bottom-[calc(3.5rem+env(safe-area-inset-bottom))] z-30 flex flex-col gap-2 border-t p-2 lg:hidden">
        <button
          type="button"
          className="flex min-h-11 items-center justify-between gap-2 rounded-lg px-2 text-left"
          aria-label="Xem món của bàn"
          disabled={lines.length === 0}
          onClick={() => {
            setCartOpen(true)
          }}
        >
          <span className="font-medium">
            {lines.length === 0 ? 'Chưa có món' : `${String(lines.length)} món`}
            {draft && <span className="text-amber-700 dark:text-amber-400"> · chưa lưu</span>}
          </span>
          <span className="font-semibold">{formatMoney(total)}</span>
        </button>
        {bar}
      </div>
      <Sheet open={cartOpen} onOpenChange={setCartOpen}>
        <SheetContent side="bottom" className="max-h-[85dvh]">
          <SheetHeader>
            <SheetTitle>Món của {title}</SheetTitle>
          </SheetHeader>
          <div className="overflow-y-auto px-4">{cart}</div>
          <div className="border-t p-4">{bar}</div>
        </SheetContent>
      </Sheet>

      {optionsOf && (
        <OptionSheet
          product={optionsOf}
          onClose={() => {
            setOptionsOf(undefined)
          }}
          onAdd={(options) => {
            edit(addOne(lines, optionsOf, options))
            setOptionsOf(undefined)
          }}
        />
      )}

      {saved && (
        <>
          <ActionsSheet
            open={panel === 'actions'}
            dirty={!!draft}
            onClose={() => {
              setPanel(undefined)
            }}
            onPick={setPanel}
            onDelete={() => {
              if (!window.confirm(`Xóa đơn của ${title}? Các món chưa thanh toán sẽ bỏ đi.`)) return
              actions.remove.mutate(
                { orderId: saved.id, version: saved.version },
                {
                  onSuccess: () => void navigate(`${base}/tables`),
                  onError: refused,
                },
              )
            }}
          />
          <PickTableSheet
            open={panel === 'move'}
            title="Chuyển sang bàn"
            empty="Không còn bàn trống."
            tables={(tables.data ?? []).filter((t) => !t.openOrder && t.id !== saved.tableId)}
            onClose={() => {
              setPanel(undefined)
            }}
            onPick={(t) => {
              actions.move.mutate(
                { orderId: saved.id, version: saved.version, tableId: t.id },
                {
                  onSuccess: (o) => {
                    keep(o)
                    void navigate(`${base}/tables/${t.id}`, { replace: true })
                  },
                  onError: refused,
                },
              )
            }}
          />
          <PickTableSheet
            open={panel === 'merge'}
            title={`Gộp bàn nào vào ${title}`}
            empty="Không có bàn nào khác đang có đơn."
            tables={(tables.data ?? []).filter((t) => t.openOrder && t.openOrder.id !== saved.id)}
            onClose={() => {
              setPanel(undefined)
            }}
            onPick={(t) => {
              const source = t.openOrder
              if (!source) return
              actions.merge.mutate(
                {
                  orderId: saved.id,
                  version: saved.version,
                  sourceOrderId: source.id,
                  sourceVersion: source.version,
                },
                {
                  onSuccess: (o) => {
                    keep(o)
                    setPanel(undefined)
                    setNotice(`Đã gộp ${t.name} vào ${title}.`)
                  },
                  onError: refused,
                },
              )
            }}
          />
          {panel === 'split' && (
            <SplitSheet
              order={saved}
              pending={actions.split.isPending}
              error={actions.split.error}
              onClose={() => {
                setPanel(undefined)
              }}
              onSplit={(parts) => {
                actions.split.mutate(
                  {
                    orderId: saved.id,
                    body: { version: saved.version, newOrderId: uuidv7(), lines: parts },
                  },
                  {
                    onSuccess: (r) => {
                      keep(r.order)
                      keep(r.split)
                      void navigate(`${base}/open-orders/${r.split.id}?pay=1`)
                    },
                    onError: (err) => {
                      if (err instanceof ApiError && err.code === 'VERSION_CONFLICT') refused(err)
                    },
                  },
                )
              }}
            />
          )}
          <CheckoutSheet
            key={round}
            storeId={storeId}
            open={paying}
            onOpenChange={setPaying}
            lines={lines}
            catalog={c}
            pending={actions.complete.isPending}
            error={actions.complete.error}
            onSubmit={(body) => {
              actions.complete.mutate(
                { orderId: saved.id, body: { ...body, version: saved.version } },
                {
                  onSuccess: (o) => {
                    setSold(o)
                    setPaying(false)
                    setRound((n) => n + 1)
                  },
                  onError: (err) => {
                    if (err instanceof ApiError && err.code === 'VERSION_CONFLICT') refused(err)
                  },
                },
              )
            }}
          />
        </>
      )}
    </div>
  )
}

function ActionsSheet(props: {
  open: boolean
  dirty: boolean
  onClose: () => void
  onPick: (p: Panel) => void
  onDelete: () => void
}) {
  const item = 'h-12 w-full justify-start text-base'
  return (
    <Sheet
      open={props.open}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom" className="sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>Thao tác với đơn</SheetTitle>
        </SheetHeader>
        <div className="flex flex-col gap-2 px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          {props.dirty && (
            <p className="text-sm text-amber-700 dark:text-amber-400">
              Có món chưa lưu: lưu đơn trước khi chuyển, gộp hay tách.
            </p>
          )}
          <Button
            variant="outline"
            className={item}
            disabled={props.dirty}
            onClick={() => {
              props.onPick('move')
            }}
          >
            Chuyển bàn
          </Button>
          <Button
            variant="outline"
            className={item}
            disabled={props.dirty}
            onClick={() => {
              props.onPick('merge')
            }}
          >
            Gộp bàn
          </Button>
          <Button
            variant="outline"
            className={item}
            disabled={props.dirty}
            onClick={() => {
              props.onPick('split')
            }}
          >
            Tách đơn
          </Button>
          <Button variant="outline" className={`${item} text-destructive`} onClick={props.onDelete}>
            Hủy đơn mở
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}

function PickTableSheet(props: {
  open: boolean
  title: string
  empty: string
  tables: DiningTable[]
  onClose: () => void
  onPick: (t: DiningTable) => void
}) {
  return (
    <Sheet
      open={props.open}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom" className="max-h-[85dvh] sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{props.title}</SheetTitle>
        </SheetHeader>
        <ul className="grid grid-cols-2 gap-2 overflow-y-auto px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          {props.tables.map((t) => (
            <li key={t.id}>
              <Button
                variant="outline"
                className="flex h-auto min-h-14 w-full flex-col"
                onClick={() => {
                  props.onPick(t)
                }}
              >
                <span className="font-semibold">{t.name}</span>
                {t.openOrder && (
                  <span className="text-muted-foreground text-sm">
                    {formatMoney(t.openOrder.total)}
                  </span>
                )}
              </Button>
            </li>
          ))}
          {props.tables.length === 0 && (
            <li className="text-muted-foreground col-span-full">{props.empty}</li>
          )}
        </ul>
      </SheetContent>
    </Sheet>
  )
}

/**
 * "Tách đơn" (M7 Q4): how much of each line goes, then "Thanh toán riêng"
 * makes an order without a table and opens its payment.
 */
function SplitSheet(props: {
  order: OpenOrder
  pending: boolean
  error: unknown
  onClose: () => void
  onSplit: (parts: { lineNo: number; quantity: string }[]) => void
}) {
  const [taken, setTaken] = useState<Partial<Record<number, string>>>({})
  const [problem, setProblem] = useState<string>()
  const lines = props.order.lines

  function submit() {
    const parts: { lineNo: number; quantity: string }[] = []
    for (const l of lines) {
      const text = taken[l.lineNo]?.trim()
      if (!text) continue
      const q = parseQuantityInput(text)
      if (q === undefined || Number(q) <= 0 || Number(q) > Number(l.quantity)) {
        setProblem(`${l.productName}: tách từ 0 đến ${formatQuantity(l.quantity)}`)
        return
      }
      parts.push({ lineNo: l.lineNo, quantity: q })
    }
    if (parts.length === 0) {
      setProblem('Chọn món cần tách')
      return
    }
    setProblem(undefined)
    props.onSplit(parts)
  }

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom" className="max-h-[85dvh] sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>Tách đơn</SheetTitle>
        </SheetHeader>
        <ul className="flex flex-1 flex-col gap-2 overflow-y-auto px-4">
          {lines.map((l) => {
            const all = taken[l.lineNo] === l.quantity
            return (
              <li key={l.lineNo} className="flex items-center gap-2">
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="font-medium">{l.productName}</span>
                  {l.options.length > 0 && (
                    <span className="text-muted-foreground text-sm">{optionText(l.options)}</span>
                  )}
                  <span className="text-muted-foreground text-sm">
                    có {formatQuantity(l.quantity)} {l.unit}
                  </span>
                </span>
                <Input
                  inputMode="decimal"
                  aria-label={`Tách ${l.productName}`}
                  placeholder="0"
                  className="h-11 w-20 text-right text-base"
                  value={taken[l.lineNo] ?? ''}
                  onChange={(e) => {
                    setTaken({ ...taken, [l.lineNo]: e.target.value })
                  }}
                />
                <Button
                  variant={all ? 'default' : 'outline'}
                  className="h-11 px-3"
                  onClick={() => {
                    setTaken({ ...taken, [l.lineNo]: all ? '' : l.quantity })
                  }}
                >
                  Hết
                </Button>
              </li>
            )
          })}
        </ul>
        <div className="flex flex-col gap-2 border-t p-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          <FormError message={problem ?? (props.error ? errorMessage(props.error) : undefined)} />
          <Button className="h-12 w-full text-base" disabled={props.pending} onClick={submit}>
            Thanh toán riêng
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}
