import { Plus, UserRound, X } from 'lucide-react'
import { useState } from 'react'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { CustomerPicker, type PickedCustomer } from '@/features/customers/CustomerPicker'
import { ApiError } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { parseMoneyInput } from '@/lib/quantity'

import type { DiscountType, OrderInput, PosCatalog, SalePaymentMethod } from './api'
import { cashSuggestions, discountAmount, subtotal, type CartLine } from './cart'
import { payLabel, payMethods } from './labels'

type PaymentRow = {
  method: SalePaymentMethod
  accountId: string
  amount: string
  tendered: string
  depositId?: string // the deposit a DEPOSIT row takes off (UC-19)
}

/** A deposit the order takes off: its amount and its customer (UC-19). */
export type CheckoutDeposit = {
  id: string
  amount: number
  customer: { id: string; name: string; phone?: string }
}

const discountLabel: Record<DiscountType, string> = {
  NONE: 'Không giảm',
  AMOUNT: 'Số tiền',
  PERCENT: '%',
}

/**
 * Payment, full screen (M4 layout decision). One payment takes the whole
 * total; "Thêm hình thức" splits it, e.g. transfer plus cash (TAX-02).
 * The customer row on top names who buys (M5 Q6); "Ghi nợ" puts all or
 * part of the total on their account and asks for one when none is chosen
 * (BR-19, Q1). Sold from a deposit (UC-19), the deposit is taken off first
 * and the customer is the deposit's. Closing the sheet keeps the cart as
 * it was.
 */
export function CheckoutSheet(props: {
  storeId: string
  open: boolean
  onOpenChange: (open: boolean) => void
  lines: CartLine[]
  catalog: PosCatalog
  pending: boolean
  error: unknown
  onSubmit: (body: Omit<OrderInput, 'id' | 'lines'>) => void
  deposit?: CheckoutDeposit
}) {
  const c = props.catalog
  const deposit = props.deposit
  const [discountType, setDiscountType] = useState<DiscountType>('NONE')
  const [discountText, setDiscountText] = useState('')
  const [rows, setRows] = useState<PaymentRow[]>(() => {
    const cash: PaymentRow = { method: 'CASH', accountId: '', amount: '', tendered: '' }
    if (!deposit) return [cash]
    const off: PaymentRow = {
      ...cash,
      method: 'DEPOSIT',
      amount: String(deposit.amount),
      depositId: deposit.id,
    }
    // A deposit of the whole price pays it all (UC-19).
    return deposit.amount >= subtotal(props.lines) ? [off] : [off, cash]
  })
  const [note, setNote] = useState('')
  const [customer, setCustomer] = useState<PickedCustomer | undefined>(deposit?.customer)
  // Picking opens from the customer row, or from "Ghi nợ" on a payment
  // row, which then becomes the debt once someone is chosen.
  const [picking, setPicking] = useState<{ debtRow?: number }>()
  const [localError, setLocalError] = useState<Partial<Record<string, string>>>({})
  const error = (field: string) => localError[field] ?? fieldError(props.error, field)

  const sub = subtotal(props.lines)
  const discountValue = parseMoneyInput(discountText) ?? 0
  const discount = discountAmount(sub, { type: discountType, value: discountValue })
  const total = sub - discount
  // One payment pays it all; with several, each says how much. Beside a
  // deposit, one other payment pays the rest.
  const amountOf = (r: PaymentRow) => {
    if (r.depositId) return deposit?.amount ?? 0
    if (rows.length === 1) return total
    if (deposit && rows.length === 2) return total - deposit.amount
    return parseMoneyInput(r.amount) ?? 0
  }
  const paid = rows.reduce((sum, r) => sum + amountOf(r), 0)
  // Several payments besides the deposit: each says how much, and can go.
  const split = rows.filter((r) => !r.depositId).length > 1
  const accountsFor = (m: SalePaymentMethod) => c.accounts.filter((a) => a.method === m)

  function update(i: number, change: Partial<PaymentRow>) {
    setRows(rows.map((r, j) => (j === i ? { ...r, ...change } : r)))
  }

  function setMethod(i: number, method: SalePaymentMethod) {
    if (method === 'DEBT' && !customer) {
      setPicking({ debtRow: i })
      return
    }
    // Q4: with one account of that kind it is the one; with several, the seller picks.
    const own = accountsFor(method)
    update(i, { method, accountId: own.length === 1 ? own[0].id : '', tendered: '' })
  }

  function submit() {
    const problems: Record<string, string> = {}
    const payments: OrderInput['payments'] = []
    rows.forEach((r, i) => {
      const amount = amountOf(r)
      if (amount <= 0) problems[`payments[${String(i)}].amount`] = 'Nhập số tiền'
      const p: OrderInput['payments'][number] = { method: r.method, amount }
      if (r.depositId) p.depositId = r.depositId
      if (r.accountId) p.accountId = r.accountId
      else if (accountsFor(r.method).length > 1)
        problems[`payments[${String(i)}].accountId`] = 'Chọn tài khoản nhận'
      if (r.method === 'CASH' && r.tendered.trim()) {
        const tendered = parseMoneyInput(r.tendered)
        if (tendered === undefined || tendered < amount) {
          problems[`payments[${String(i)}].tendered`] = 'Khách đưa ít hơn số phải trả'
        } else p.tendered = tendered
      }
      payments.push(p)
    })
    if (rows.some((r) => r.method === 'DEBT') && !customer)
      problems.customerId = 'Chọn khách để ghi nợ'
    if (rows.length > 1 && paid !== total)
      problems.payments = `Các khoản cộng lại phải bằng ${formatMoney(total)}`
    if (discountType !== 'NONE' && discountValue <= 0) problems['discount.value'] = 'Nhập mức giảm'
    setLocalError(problems)
    if (Object.keys(problems).length > 0) return
    const body: Omit<OrderInput, 'id' | 'lines'> = { payments }
    if (customer) body.customerId = customer.id
    if (discountType !== 'NONE') body.discount = { type: discountType, value: discountValue }
    if (note.trim()) body.note = note
    props.onSubmit(body)
  }

  // Errors about cart lines (BR-13, Q1) are shown here too, with the product's name.
  const lineProblems =
    props.error instanceof ApiError
      ? (props.error.problem?.errors ?? []).flatMap((e) => {
          const m = /^lines\[(\d+)\]/.exec(e.field)
          const line = m ? props.lines[Number(m[1])] : undefined
          return line ? [`${line.name}: ${e.message}`] : []
        })
      : []
  const priceChanged = props.error instanceof ApiError && props.error.code === 'PRICE_CHANGED'
  // Q8: the cap is shown next to the discount, once.
  const capped = props.error instanceof ApiError && props.error.code === 'DISCOUNT_CAP'

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent side="bottom" className="h-dvh max-h-dvh sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle className="text-lg">Thanh toán</SheetTitle>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-4 overflow-y-auto px-4">
          <div className="flex flex-col gap-1">
            {customer ? (
              <div className="flex min-h-12 items-center gap-2 rounded-xl border px-3">
                <UserRound className="size-5 shrink-0" aria-hidden />
                <button
                  type="button"
                  className="flex min-h-11 min-w-0 flex-1 flex-col justify-center text-left"
                  aria-label={`Khách hàng: ${customer.name}. Đổi khách`}
                  disabled={!!deposit} // the deposit's customer buys (UC-19)
                  onClick={() => {
                    setPicking({})
                  }}
                >
                  <span className="truncate font-medium">{customer.name}</span>
                  <span className="text-muted-foreground text-xs">
                    {customer.phone ?? 'Không có SĐT'}
                    {(customer.debt ?? 0) > 0 && ` · đang nợ ${formatMoney(customer.debt ?? 0)}`}
                  </span>
                </button>
                {!deposit && (
                  <Button
                    variant="ghost"
                    className="size-11"
                    aria-label="Bỏ chọn khách"
                    onClick={() => {
                      setCustomer(undefined)
                    }}
                  >
                    <X aria-hidden />
                  </Button>
                )}
              </div>
            ) : (
              <button
                type="button"
                className="text-muted-foreground flex min-h-12 items-center gap-2 rounded-xl border border-dashed px-3 text-left"
                onClick={() => {
                  setPicking({})
                }}
              >
                <UserRound className="size-5" aria-hidden />
                Khách hàng: <span className="text-primary font-medium">+ Chọn khách</span>
              </button>
            )}
            {error('customerId') && (
              <p className="text-destructive text-sm">{error('customerId')}</p>
            )}
          </div>

          <dl className="flex flex-col gap-1">
            <div className="flex justify-between">
              <dt>Tạm tính ({props.lines.length} món)</dt>
              <dd>{formatMoney(sub)}</dd>
            </div>
            {discount > 0 && (
              <div className="flex justify-between">
                <dt>Giảm giá</dt>
                <dd>−{formatMoney(discount)}</dd>
              </div>
            )}
            <div className="flex justify-between text-2xl font-bold">
              <dt>Cần thu</dt>
              <dd>{formatMoney(total)}</dd>
            </div>
          </dl>

          {c.maxDiscountPercent > 0 && (
            <fieldset className="flex flex-col gap-2">
              <legend className="mb-1 text-sm font-medium">
                Giảm giá{c.maxDiscountPercent < 100 && ` (tối đa ${String(c.maxDiscountPercent)}%)`}
              </legend>
              <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Kiểu giảm giá">
                {(Object.keys(discountLabel) as DiscountType[]).map((t) => (
                  <button
                    key={t}
                    type="button"
                    role="radio"
                    aria-checked={discountType === t}
                    className={`h-11 rounded-lg border text-sm ${discountType === t ? 'border-primary ring-primary ring-2' : ''}`}
                    onClick={() => {
                      setDiscountType(t)
                      setDiscountText('')
                    }}
                  >
                    {discountLabel[t]}
                  </button>
                ))}
              </div>
              {discountType !== 'NONE' && (
                <Field
                  label={discountType === 'PERCENT' ? 'Giảm bao nhiêu %' : 'Giảm bao nhiêu đồng'}
                  inputMode="numeric"
                  value={discountText}
                  error={
                    error('discount.value') ??
                    (props.error instanceof ApiError && props.error.code === 'DISCOUNT_CAP'
                      ? props.error.message
                      : undefined)
                  }
                  onChange={(e) => {
                    setDiscountText(e.target.value)
                  }}
                />
              )}
            </fieldset>
          )}

          <fieldset className="flex flex-col gap-3">
            <legend className="mb-1 text-sm font-medium">Khách trả</legend>
            {rows.map((r, i) => {
              if (r.depositId) {
                return (
                  <p
                    key={i}
                    className="bg-muted flex min-h-12 items-center justify-between rounded-xl px-3 font-medium"
                  >
                    <span>{payLabel.DEPOSIT}</span>
                    <span>{formatMoney(amountOf(r))}</span>
                  </p>
                )
              }
              const own = accountsFor(r.method)
              const amount = amountOf(r)
              const tendered = parseMoneyInput(r.tendered)
              return (
                <div key={i} className="flex flex-col gap-2 rounded-xl border p-3">
                  <div className="flex items-center gap-1">
                    <div
                      className="grid flex-1 grid-cols-4 gap-1"
                      role="radiogroup"
                      aria-label="Hình thức"
                    >
                      {payMethods.map((m) => (
                        <button
                          key={m}
                          type="button"
                          role="radio"
                          aria-checked={r.method === m}
                          className={`h-11 rounded-lg border px-0.5 text-xs leading-tight ${r.method === m ? 'border-primary ring-primary ring-2' : ''}`}
                          onClick={() => {
                            setMethod(i, m)
                          }}
                        >
                          {payLabel[m]}
                        </button>
                      ))}
                    </div>
                    {split && (
                      <Button
                        variant="ghost"
                        className="size-11"
                        aria-label="Bỏ khoản này"
                        onClick={() => {
                          setRows(rows.filter((_, j) => j !== i))
                        }}
                      >
                        <X aria-hidden />
                      </Button>
                    )}
                  </div>
                  {error(`payments[${String(i)}].method`) && (
                    <p className="text-destructive text-sm">
                      {error(`payments[${String(i)}].method`)}
                    </p>
                  )}
                  {r.method === 'DEBT' && customer && (
                    <p className="text-muted-foreground text-sm">Ghi vào nợ của {customer.name}</p>
                  )}
                  {deposit && !split && (
                    <p className="text-sm">
                      Trả thêm <b>{formatMoney(amount)}</b>
                    </p>
                  )}
                  {split && (
                    <Field
                      label="Số tiền"
                      inputMode="numeric"
                      value={r.amount}
                      error={error(`payments[${String(i)}].amount`)}
                      onChange={(e) => {
                        update(i, { amount: e.target.value })
                      }}
                    />
                  )}
                  {own.length > 1 && (
                    <SelectField
                      label="Tài khoản nhận"
                      value={r.accountId}
                      error={error(`payments[${String(i)}].accountId`)}
                      onChange={(e) => {
                        update(i, { accountId: e.target.value })
                      }}
                    >
                      <option value="">Chọn tài khoản</option>
                      {own.map((a) => (
                        <option key={a.id} value={a.id}>
                          {a.name}
                          {a.last4 ? ` ··${a.last4}` : ''}
                        </option>
                      ))}
                    </SelectField>
                  )}
                  {own.length === 1 && (
                    <p className="text-muted-foreground text-sm">
                      Vào {own[0].name}
                      {own[0].last4 ? ` ··${own[0].last4}` : ''}
                    </p>
                  )}
                  {r.method === 'CASH' && amount > 0 && (
                    <>
                      <Field
                        label="Khách đưa"
                        hint="Không bắt buộc"
                        inputMode="numeric"
                        value={r.tendered}
                        error={error(`payments[${String(i)}].tendered`)}
                        onChange={(e) => {
                          update(i, { tendered: e.target.value })
                        }}
                      />
                      <div className="flex flex-wrap gap-1">
                        {cashSuggestions(amount).map((v) => (
                          <button
                            key={v}
                            type="button"
                            className="h-11 rounded-lg border px-3 text-sm"
                            onClick={() => {
                              update(i, { tendered: String(v) })
                            }}
                          >
                            {v === amount ? 'Đủ tiền' : formatMoney(v)}
                          </button>
                        ))}
                      </div>
                      {tendered !== undefined && tendered > amount && (
                        <p className="text-xl font-bold text-green-700">
                          Tiền thối {formatMoney(tendered - amount)}
                        </p>
                      )}
                    </>
                  )}
                </div>
              )
            })}
            {rows.length > 1 && paid !== total && (
              <p
                className={
                  localError.payments ? 'text-destructive text-sm' : 'text-muted-foreground text-sm'
                }
              >
                {paid < total
                  ? `Còn thiếu ${formatMoney(total - paid)}`
                  : `Thừa ${formatMoney(paid - total)}`}
              </p>
            )}
            {rows.length < (deposit ? 4 : 3) && (
              <Button
                variant="outline"
                className="h-11"
                onClick={() => {
                  // Each payment keeps what it covered; the new one takes the rest.
                  setRows([
                    ...rows.map((r) => (r.depositId ? r : { ...r, amount: String(amountOf(r)) })),
                    {
                      method: 'BANK_TRANSFER',
                      accountId: autoAccount('BANK_TRANSFER'),
                      amount: '',
                      tendered: '',
                    },
                  ])
                }}
              >
                <Plus aria-hidden /> Thêm hình thức
              </Button>
            )}
          </fieldset>

          <Field
            label="Ghi chú"
            hint="Không bắt buộc"
            value={note}
            onChange={(e) => {
              setNote(e.target.value)
            }}
          />
        </div>
        <div className="flex flex-col gap-2 border-t p-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          {priceChanged && (
            <p className="text-destructive text-sm" role="alert">
              Giá vừa thay đổi, giỏ đã lấy giá mới. Kiểm tra số tiền rồi bấm lại.
            </p>
          )}
          {lineProblems.length > 0 && !priceChanged && (
            <ul className="text-destructive text-sm" role="alert">
              {lineProblems.map((m) => (
                <li key={m}>{m}</li>
              ))}
            </ul>
          )}
          <FormError
            message={
              lineProblems.length > 0 || priceChanged || capped ? undefined : formError(props.error)
            }
          />
          <Button
            className="h-12 text-base"
            disabled={props.pending || props.lines.length === 0}
            onClick={submit}
          >
            {props.pending ? 'Đang gửi…' : `Hoàn tất ${formatMoney(total)}`}
          </Button>
        </div>
        {/* Inside the content: clicks in the picker are not "outside" this sheet. */}
        <CustomerPicker
          storeId={props.storeId}
          open={picking !== undefined}
          onOpenChange={(open) => {
            if (!open) setPicking(undefined)
          }}
          onPick={(c) => {
            setCustomer(c)
            const row = picking?.debtRow
            if (row !== undefined) update(row, { method: 'DEBT', accountId: '', tendered: '' })
            setLocalError({ ...localError, customerId: undefined })
          }}
        />
      </SheetContent>
    </Sheet>
  )

  function autoAccount(m: SalePaymentMethod): string {
    const own = accountsFor(m)
    return own.length === 1 ? own[0].id : ''
  }
}
