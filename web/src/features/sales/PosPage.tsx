import { ListOrdered, ShoppingCart } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useDeposit } from '@/features/deposits/api'
import { DepositSheet } from '@/features/deposits/DepositSheet'
import { lookupSerial } from '@/features/inventory/api'
import { useStore } from '@/features/stores/api'
import { ApiError, errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { uuidv7 } from '@/lib/id'
import { can } from '@/lib/permissions'
import { isSerial, normalizeSerial } from '@/lib/serial'
import { statusLabel } from '@/lib/stores'

import { useCreateOrder, usePosCatalog, type Order, type OrderInput, type PosProduct } from './api'
import { addOne, addUnit, reprice, subtotal, useCart } from './cart'
import { CheckoutSheet } from './CheckoutSheet'
import { CartList, Menu, PayButton, SoldView } from './PosParts'
import { OptionSheet } from './OptionSheet'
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
        <Menu
          catalog={c}
          lines={lines}
          disabled={readOnly}
          q={q}
          onSearch={(text) => {
            setQ(text)
            setSearchNote(undefined)
          }}
          onEnter={() => void addBySerial()}
          onTap={(p) => {
            if (p.stockTracking === 'SERIAL') setUnitsOf(p)
            else if (p.optionGroups.length > 0) setOptionsOf(p)
            else setLines(addOne(lines, p))
          }}
        >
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
        </Menu>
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
