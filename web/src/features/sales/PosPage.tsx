import { CircleCheck, ListOrdered, Minus, Plus, Search, ShoppingCart, X } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import { lineField } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useDeposit } from '@/features/deposits/api'
import { DepositSheet } from '@/features/deposits/DepositSheet'
import { lookupSerial } from '@/features/inventory/api'
import { useStore } from '@/features/stores/api'
import { ApiError, errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { uuidv7 } from '@/lib/id'
import { formatQuantity, parseQuantityInput } from '@/lib/quantity'
import { can } from '@/lib/permissions'
import { isSerial, normalizeSerial } from '@/lib/serial'
import { statusLabel } from '@/lib/stores'

import { useCreateOrder, usePosCatalog, type Order, type OrderInput, type PosProduct } from './api'
import {
  addOne,
  addUnit,
  countOf,
  lineKey,
  lineTotal,
  remove,
  reprice,
  setQuantity,
  subtotal,
  useCart,
  type CartLine,
} from './cart'
import { CheckoutSheet } from './CheckoutSheet'
import { OptionSheet } from './OptionSheet'
import { optionText, orderReceipt } from './receipt'
import { ReceiptActions } from './ReceiptActions'
import { UnitSheet } from './UnitSheet'

/**
 * The till (UC-16, M4 layout decision): a two-column grid of big tiles by
 * category, one tap adds one; a cart bar at the bottom that opens the cart
 * on phones, the cart as a right column on tablets; payment in a
 * full-screen sheet; then a "sold" screen that waits for "Đơn mới".
 */
export function PosPage() {
  const { storeId = '' } = useParams()
  const store = useStore(storeId)
  const catalog = usePosCatalog(storeId)
  const [lines, setLines] = useCart(storeId)
  const [category, setCategory] = useState<string>()
  const [q, setQ] = useState('')
  const [cartOpen, setCartOpen] = useState(false)
  const [paying, setPaying] = useState(false)
  const [sold, setSold] = useState<Order>()
  const [unitsOf, setUnitsOf] = useState<PosProduct>()
  const [optionsOf, setOptionsOf] = useState<PosProduct>()
  const [depositFor, setDepositFor] = useState<{
    product: PosProduct
    unit: { id: string; serial: string }
  }>()
  // UC-19: "Bán" on a deposit opens the till with ?deposit=.
  const [params, setParams] = useSearchParams()
  const fromDeposit = useDeposit(storeId, params.get('deposit') ?? undefined)
  const [searchNote, setSearchNote] = useState<string>()
  // One id per attempt. It is kept while the network fails, so a resend
  // returns the order already made (BR-17), and replaced as soon as the
  // server has answered, so an edited cart is a new order (Q7).
  const [id, setId] = useState(uuidv7)
  // Each sale starts the payment sheet afresh: no discount or split left over.
  const [round, setRound] = useState(0)
  const create = useCreateOrder(storeId)

  if (store.isPending || catalog.isPending)
    return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (store.isError) return <p className="text-destructive p-4">{errorMessage(store.error)}</p>
  if (catalog.isError) return <p className="text-destructive p-4">{errorMessage(catalog.error)}</p>
  if (sold) {
    return (
      <SoldView
        order={sold}
        storeId={storeId}
        onNext={() => {
          setSold(undefined)
        }}
      />
    )
  }

  const c = catalog.data
  const readOnly = store.data.status !== 'ACTIVE'
  const takesDeposits =
    store.data.capabilities.includes('serial.deposit') &&
    can(store.data.role, 'deposit.create') &&
    !readOnly
  const deposit = fromDeposit.data?.status === 'ACTIVE' ? fromDeposit.data : undefined
  // The deposit is taken off while its phone is in the cart.
  const depositInCart =
    deposit && lines.some((l) => l.serialUnitId === deposit.serialUnitId) ? deposit : undefined
  const key = (s: string) =>
    s.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase()
  const shown = c.products.filter(
    (p) => (!category || p.categoryId === category) && key(p.name).includes(key(q.trim())),
  )
  // Only categories that have something to sell get a chip.
  const categories = c.categories.filter((cat) => c.products.some((p) => p.categoryId === cat.id))
  const total = subtotal(lines)
  const items = lines.length

  function submit(body: Omit<OrderInput, 'id' | 'lines'>) {
    const input: OrderInput = {
      ...body,
      id,
      lines: lines.map((l) => ({
        productId: l.productId,
        quantity: l.quantity,
        unitPrice: l.unitPrice,
        ...(l.serialUnitId ? { serialUnitId: l.serialUnitId } : {}),
        ...(l.options ? { optionIds: l.options.map((o) => o.optionId) } : {}),
      })),
    }
    create.mutate(input, {
      onSuccess: (order) => {
        setSold(order)
        if (params.has('deposit')) setParams({}, { replace: true })
        setLines([])
        setPaying(false)
        setCartOpen(false)
        setId(uuidv7())
        setRound((n) => n + 1)
        create.reset()
      },
      onError: (err) => {
        if (!(err instanceof ApiError)) return
        setId(uuidv7())
        // Q1: take the new prices and let the seller look before paying again.
        if (err.code === 'PRICE_CHANGED') {
          void catalog.refetch().then((r) => {
            if (r.data) setLines((cur) => reprice(cur, r.data.products))
          })
        }
      },
    })
  }

  // M6 plan Q3: a serial typed or scanned in the search box puts its unit
  // in the cart, if it is in stock here.
  async function addBySerial() {
    const serial = normalizeSerial(q)
    if (!isSerial(serial)) return
    setSearchNote(undefined)
    try {
      const found = await lookupSerial(storeId, serial)
      const unit = found.find((w) => w.unit.status === 'IN_STOCK')
      const product = unit && c.products.find((p) => p.id === unit.unit.productId)
      if (unit && product) {
        setLines(addUnit(lines, product, unit.unit))
        setQ('')
        return
      }
      setSearchNote(
        found.some((w) => w.unit.status === 'RESERVED')
          ? `Máy ${serial} đang giữ cọc: bán từ phiếu cọc.`
          : `Không có máy ${serial} trong kho.`,
      )
    } catch (err) {
      setSearchNote(errorMessage(err))
    }
  }

  const cart = (
    <CartList
      lines={lines}
      error={create.error}
      onChange={(next) => {
        setLines(next)
      }}
    />
  )

  return (
    <div className="mx-auto w-full max-w-5xl lg:grid lg:grid-cols-[1fr_22rem] lg:gap-4 lg:p-4">
      <section className="flex flex-col gap-3 p-4 lg:p-0">
        <div className="flex items-center justify-between gap-2">
          <h1 className="text-xl font-semibold">Bán hàng</h1>
          <Button asChild variant="outline" className="h-11">
            <Link to={`/stores/${storeId}/orders`}>
              <ListOrdered aria-hidden /> Đơn hôm nay
            </Link>
          </Button>
        </div>
        {readOnly && (
          <p className="rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950">
            {statusLabel[store.data.status]}: cửa hàng không bán được.
          </p>
        )}
        <div className="relative">
          <Search className="text-muted-foreground absolute top-3.5 left-3 size-4" aria-hidden />
          <Input
            type="search"
            aria-label="Tìm sản phẩm"
            placeholder="Tìm sản phẩm"
            className="h-11 pl-9 text-base"
            value={q}
            onChange={(e) => {
              setQ(e.target.value)
              setSearchNote(undefined)
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                void addBySerial()
              }
            }}
          />
        </div>
        {searchNote && <p className="text-destructive text-sm">{searchNote}</p>}
        {deposit && !depositInCart && (
          <div className="flex flex-col gap-2 rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950">
            <p>
              Bán từ phiếu cọc của <b>{deposit.customer.name}</b>: {deposit.productName} ·{' '}
              <span className="font-mono">{deposit.serial}</span>, đã cọc{' '}
              {formatMoney(deposit.amount)}.
            </p>
            <Button
              className="h-11"
              onClick={() => {
                const product = c.products.find((p) => p.id === deposit.productId)
                if (!product) return
                setLines([
                  {
                    productId: product.id,
                    name: product.name,
                    unit: product.unit,
                    unitPrice: product.sellPrice,
                    quantity: '1',
                    serialUnitId: deposit.serialUnitId,
                    serial: deposit.serial,
                  },
                ])
                setPaying(true)
              }}
            >
              Đưa máy vào giỏ và thanh toán
            </Button>
          </div>
        )}
        {categories.length > 0 && (
          <div
            className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-1"
            role="radiogroup"
            aria-label="Nhóm"
          >
            {[{ id: undefined, name: 'Tất cả' }, ...categories].map((cat) => (
              <button
                key={cat.id ?? 'all'}
                type="button"
                role="radio"
                aria-checked={category === cat.id}
                className={`h-11 shrink-0 rounded-full border px-4 text-sm ${
                  category === cat.id ? 'bg-primary text-primary-foreground border-primary' : ''
                }`}
                onClick={() => {
                  setCategory(cat.id)
                }}
              >
                {cat.name}
              </button>
            ))}
          </div>
        )}
        <ul className="grid grid-cols-2 gap-2 pb-24 sm:grid-cols-3 lg:pb-4">
          {shown.map((p) => (
            <li key={p.id}>
              <Tile
                product={p}
                inCart={countOf(lines, p.id)}
                allowNegative={c.allowNegativeStock}
                disabled={readOnly}
                onTap={() => {
                  if (p.stockTracking === 'SERIAL') setUnitsOf(p)
                  else if (p.optionGroups.length > 0) setOptionsOf(p)
                  else setLines(addOne(lines, p))
                }}
              />
            </li>
          ))}
          {shown.length === 0 && (
            <li className="text-muted-foreground col-span-full p-2">
              {c.products.length === 0
                ? 'Chưa có sản phẩm nào để bán. Thêm ở tab Sản phẩm và bật "Bán được".'
                : 'Không có sản phẩm nào khớp.'}
            </li>
          )}
        </ul>
      </section>

      {/* Tablet and up: the cart is always in view. */}
      <aside className="hidden lg:sticky lg:top-4 lg:flex lg:max-h-[calc(100dvh-6rem)] lg:flex-col lg:gap-3 lg:rounded-xl lg:border lg:p-3">
        <h2 className="font-semibold">Giỏ hàng</h2>
        <div className="flex-1 overflow-y-auto">{cart}</div>
        <PayButton
          total={total}
          disabled={items === 0 || readOnly}
          onClick={() => {
            setPaying(true)
          }}
        />
      </aside>

      {/* Phone: the cart bar above the tabs. */}
      <div className="bg-background fixed inset-x-0 bottom-[calc(3.5rem+env(safe-area-inset-bottom))] z-30 flex gap-2 border-t p-2 lg:hidden">
        <button
          type="button"
          className="flex min-h-12 flex-1 items-center gap-2 rounded-lg px-2 text-left"
          aria-label="Xem giỏ hàng"
          disabled={items === 0}
          onClick={() => {
            setCartOpen(true)
          }}
        >
          <ShoppingCart className="size-5" aria-hidden />
          <span className="font-medium">
            {items === 0 ? 'Giỏ trống' : `${String(items)} món · ${formatMoney(total)}`}
          </span>
        </button>
        <Button
          className="h-12 px-5 text-base"
          disabled={items === 0 || readOnly}
          onClick={() => {
            setPaying(true)
          }}
        >
          Thanh toán
        </Button>
      </div>
      <Sheet open={cartOpen} onOpenChange={setCartOpen}>
        <SheetContent side="bottom" className="max-h-[85dvh]">
          <SheetHeader>
            <SheetTitle>Giỏ hàng</SheetTitle>
          </SheetHeader>
          <div className="overflow-y-auto px-4">{cart}</div>
          <div className="border-t p-4">
            <PayButton
              total={total}
              disabled={items === 0 || readOnly}
              onClick={() => {
                setCartOpen(false)
                setPaying(true)
              }}
            />
          </div>
        </SheetContent>
      </Sheet>

      {unitsOf && (
        <UnitSheet
          storeId={storeId}
          product={unitsOf}
          inCart={new Set(lines.flatMap((l) => (l.serialUnitId ? [l.serialUnitId] : [])))}
          onClose={() => {
            setUnitsOf(undefined)
          }}
          onAdd={(units) => {
            setLines(units.reduce((cur, u) => addUnit(cur, unitsOf, u), lines))
            setUnitsOf(undefined)
          }}
          extra={
            takesDeposits
              ? (u) => (
                  <Button
                    variant="outline"
                    className="h-11"
                    onClick={() => {
                      setDepositFor({ product: unitsOf, unit: u })
                      setUnitsOf(undefined)
                    }}
                  >
                    Nhận cọc
                  </Button>
                )
              : undefined
          }
        />
      )}
      {optionsOf && (
        <OptionSheet
          product={optionsOf}
          onClose={() => {
            setOptionsOf(undefined)
          }}
          onAdd={(options) => {
            setLines(addOne(lines, optionsOf, options))
            setOptionsOf(undefined)
          }}
        />
      )}
      {depositFor && (
        <DepositSheet
          storeId={storeId}
          product={depositFor.product}
          unit={depositFor.unit}
          onClose={() => {
            setDepositFor(undefined)
          }}
        />
      )}

      <CheckoutSheet
        key={`${String(round)}:${depositInCart?.id ?? ''}`}
        storeId={storeId}
        deposit={depositInCart}
        open={paying}
        onOpenChange={setPaying}
        lines={lines}
        catalog={c}
        pending={create.isPending}
        error={create.error}
        onSubmit={submit}
      />
    </div>
  )
}

function PayButton(props: { total: number; disabled: boolean; onClick: () => void }) {
  return (
    <Button className="h-12 w-full text-base" disabled={props.disabled} onClick={props.onClick}>
      Thanh toán {formatMoney(props.total)}
    </Button>
  )
}

/** A big tile: name, price, stock left. A tap adds one. */
function Tile(props: {
  product: PosProduct
  inCart: number
  allowNegative: boolean
  disabled: boolean
  onTap: () => void
}) {
  const p = props.product
  const left = p.onHand === undefined ? undefined : Number(p.onHand) - props.inCart
  // BR-13: when the store does not sell below zero, an empty tile cannot add
  // more; a serial product never sells below zero.
  const serial = p.stockTracking === 'SERIAL'
  const out = left !== undefined && left <= 0 && (!props.allowNegative || serial)
  return (
    <button
      type="button"
      disabled={props.disabled || out}
      aria-label={`${p.name}, ${formatMoney(p.sellPrice)}${props.inCart ? `, đã chọn ${String(props.inCart)}` : ''}`}
      className={`relative flex min-h-24 w-full flex-col justify-between rounded-xl border p-3 text-left active:scale-[0.98] disabled:opacity-50 ${
        props.inCart ? 'border-primary bg-primary/5' : ''
      }`}
      onClick={props.onTap}
    >
      <span className="line-clamp-2 pr-6 font-medium">{p.name}</span>
      <span className="flex items-end justify-between gap-1">
        <span className="font-semibold">{formatMoney(p.sellPrice)}</span>
        {left !== undefined && (
          <span className={`text-xs ${left <= 0 ? 'text-destructive' : 'text-muted-foreground'}`}>
            {out ? 'Hết hàng' : `còn ${formatQuantity(String(left))}${serial ? ' máy' : ''}`}
          </span>
        )}
      </span>
      {props.inCart > 0 && (
        <span className="bg-primary text-primary-foreground absolute top-2 right-2 grid min-w-6 place-items-center rounded-full px-1.5 text-xs font-semibold">
          {formatQuantity(String(props.inCart))}
        </span>
      )}
    </button>
  )
}

/** The cart's lines: − quantity +, the line total, and the server's word on a line. */
function CartList(props: {
  lines: CartLine[]
  error: unknown
  onChange: (lines: CartLine[]) => void
}) {
  const lineError = (i: number) => {
    if (!(props.error instanceof ApiError)) return undefined
    const errs = props.error.problem?.errors ?? []
    return ['quantity', 'unitPrice', 'productId', 'serialUnitId', 'optionIds']
      .map((f) => errs.find((e) => e.field === lineField(i, f))?.message)
      .find(Boolean)
  }
  if (props.lines.length === 0)
    return <p className="text-muted-foreground py-4">Chạm vào sản phẩm để thêm.</p>
  return (
    <ul className="flex flex-col divide-y">
      {props.lines.map((l, i) => (
        <li key={lineKey(l)} className="flex flex-col gap-1 py-2">
          <div className="flex items-center justify-between gap-2">
            <span className="font-medium">{l.name}</span>
            <span className="font-semibold">{formatMoney(lineTotal(l))}</span>
          </div>
          {l.options && (
            <span className="text-muted-foreground text-sm">{optionText(l.options)}</span>
          )}
          {l.serialUnitId ? (
            // A unit is one line of one (UC-18): it is removed, not counted.
            <div className="flex items-center justify-between gap-2">
              <span className="text-muted-foreground font-mono text-sm">IMEI {l.serial}</span>
              <Button
                variant="ghost"
                className="size-11"
                aria-label={`Bỏ máy ${l.serial ?? ''}`}
                onClick={() => {
                  props.onChange(remove(props.lines, lineKey(l)))
                }}
              >
                <X aria-hidden />
              </Button>
            </div>
          ) : (
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                className="size-11"
                aria-label={`Bớt ${l.name}`}
                onClick={() => {
                  const n = Number(l.quantity) - 1
                  props.onChange(
                    n > 0
                      ? setQuantity(props.lines, lineKey(l), String(n))
                      : remove(props.lines, lineKey(l)),
                  )
                }}
              >
                <Minus aria-hidden />
              </Button>
              <QuantityInput
                line={l}
                onChange={(quantity) => {
                  props.onChange(setQuantity(props.lines, lineKey(l), quantity))
                }}
              />
              <Button
                variant="outline"
                className="size-11"
                aria-label={`Thêm ${l.name}`}
                onClick={() => {
                  props.onChange(
                    setQuantity(
                      props.lines,
                      lineKey(l),
                      String(Math.floor(Number(l.quantity)) + 1),
                    ),
                  )
                }}
              >
                <Plus aria-hidden />
              </Button>
              <span className="text-muted-foreground text-sm">
                × {formatMoney(l.unitPrice)}/{l.unit}
              </span>
            </div>
          )}
          {lineError(i) && <p className="text-destructive text-sm">{lineError(i)}</p>}
        </li>
      ))}
    </ul>
  )
}

/** Typed quantities such as "0,5" kg; the cart keeps the last valid one. */
function QuantityInput(props: { line: CartLine; onChange: (quantity: string) => void }) {
  const [text, setText] = useState<string>()
  const shown = text ?? formatQuantity(props.line.quantity).replace(/\./g, '')
  return (
    <Input
      inputMode="decimal"
      aria-label={`Số lượng ${props.line.name}`}
      className="h-11 w-20 text-center text-base"
      value={shown}
      onChange={(e) => {
        setText(e.target.value)
        const q = parseQuantityInput(e.target.value)
        if (q !== undefined && Number(q) > 0) props.onChange(q)
      }}
      onBlur={() => {
        setText(undefined)
      }}
    />
  )
}

/**
 * After a sale (M4 layout decision): number, total, change and the debt
 * put on the customer (M5), In · Chia sẻ · Đơn mới.
 */
function SoldView(props: { order: Order; storeId: string; onNext: () => void }) {
  const o = props.order
  const change = o.payments.reduce((sum, p) => sum + p.change, 0)
  const debt = o.payments.reduce((sum, p) => sum + (p.method === 'DEBT' ? p.amount : 0), 0)
  return (
    <section className="mx-auto flex w-full max-w-md flex-col items-center gap-4 p-6 text-center">
      <CircleCheck className="size-16 text-green-600" aria-hidden />
      <h1 className="text-xl font-semibold">Đã bán · Đơn {o.number}</h1>
      <p className="text-3xl font-bold">{formatMoney(o.total)}</p>
      {change > 0 && (
        <p className="w-full rounded-xl border-2 border-green-600 p-4 text-2xl font-bold">
          Tiền thối {formatMoney(change)}
        </p>
      )}
      {debt > 0 && o.customer && (
        <p className="w-full rounded-xl border p-3 text-lg">
          Ghi nợ <b>{formatMoney(debt)}</b> cho {o.customer.name}
        </p>
      )}
      <ReceiptActions receipt={orderReceipt(o)} />
      <Button className="h-12 w-full text-base" autoFocus onClick={props.onNext}>
        Đơn mới
      </Button>
      <Link
        to={`/stores/${props.storeId}/orders/${o.id}`}
        className="text-muted-foreground text-sm underline"
      >
        Xem chi tiết đơn
      </Link>
    </section>
  )
}
