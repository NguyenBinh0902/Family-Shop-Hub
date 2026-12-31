import { CircleCheck, Minus, Plus, Search, X } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'

import { lineField } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ApiError } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { formatQuantity, parseQuantityInput } from '@/lib/quantity'

import type { Order, PosCatalog, PosProduct } from './api'
import { countOf, lineKey, lineTotal, remove, setQuantity, type CartLine } from './cart'
import { optionText, orderReceipt } from './receipt'
import { ReceiptActions } from './ReceiptActions'

/* The till's pieces, shared by the counter (UC-16) and table orders (UC-17). */

/**
 * The menu (UC-16): search, a chip per category with something to sell, and
 * the tiles. The till and a table order show the same one.
 */
export function Menu(props: {
  catalog: PosCatalog
  lines: CartLine[]
  disabled: boolean
  q: string
  onSearch: (q: string) => void
  onEnter?: () => void
  onTap: (p: PosProduct) => void
  children?: ReactNode
}) {
  const c = props.catalog
  const [category, setCategory] = useState<string>()
  const q = props.q
  const key = (s: string) =>
    s.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase()
  const shown = c.products.filter(
    (p) => (!category || p.categoryId === category) && key(p.name).includes(key(q.trim())),
  )
  // Only categories that have something to sell get a chip.
  const categories = c.categories.filter((cat) => c.products.some((p) => p.categoryId === cat.id))
  return (
    <>
      <div className="relative">
        <Search className="text-muted-foreground absolute top-3.5 left-3 size-4" aria-hidden />
        <Input
          type="search"
          aria-label="Tìm sản phẩm"
          placeholder="Tìm sản phẩm"
          className="h-11 pl-9 text-base"
          value={props.q}
          onChange={(e) => {
            props.onSearch(e.target.value)
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              props.onEnter?.()
            }
          }}
        />
      </div>
      {props.children}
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
              inCart={countOf(props.lines, p.id)}
              allowNegative={c.allowNegativeStock}
              disabled={props.disabled}
              onTap={() => {
                props.onTap(p)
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
    </>
  )
}

export function PayButton(props: { total: number; disabled: boolean; onClick: () => void }) {
  return (
    <Button className="h-12 w-full text-base" disabled={props.disabled} onClick={props.onClick}>
      Thanh toán {formatMoney(props.total)}
    </Button>
  )
}

/** A big tile: name, price, stock left. A tap adds one. */
export function Tile(props: {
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
export function CartList(props: {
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
export function SoldView(props: {
  order: Order
  storeId: string
  onNext: () => void
  nextLabel?: string
}) {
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
        {props.nextLabel ?? 'Đơn mới'}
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
