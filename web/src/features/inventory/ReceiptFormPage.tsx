import { Plus, Search, X } from 'lucide-react'
import { useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError, lineField } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useProducts, type Product } from '@/features/catalog/api'
import { formatMoney } from '@/lib/format/format'
import { uuidv7 } from '@/lib/id'
import { parseMoneyInput, parseQuantityInput } from '@/lib/quantity'

import {
  useCreateReceipt,
  useCreateSupplier,
  usePaymentAccounts,
  useSuppliers,
  type PaymentMethod,
  type PurchaseReceiptInput,
} from './api'
import { paymentLabel } from './labels'
import { SerialLineEditor, type UnitRow } from './SerialLineEditor'

/** A receipt line: a quantity and its total, or the units of a serial product (UC-13). */
type Line = {
  productId: string
  name: string
  unit: string
  quantity: string
  lineTotal: string
  serial: boolean
  units: UnitRow[]
}

const lineAmount = (l: Line) =>
  l.serial
    ? l.units.reduce((sum, u) => sum + (parseMoneyInput(u.unitCost) ?? 0), 0)
    : (parseMoneyInput(l.lineTotal) ?? 0)

/**
 * UC-12 on one page (M3 layout decision): supplier, lines of quantity and
 * line total with the derived unit price, then payment and the total fixed
 * at the bottom. ?products=a,b starts with those lines (from the Kho tab).
 * A serial product's line lists its units instead, each with its cost
 * (UC-13).
 */
export function ReceiptFormPage() {
  const { storeId = '' } = useParams()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const all = useProducts(storeId)
  // Products with stock: counted, or by serial (UC-13).
  const stocked = all.data?.filter((p) => p.stockTracking !== 'NONE')
  const products = { data: stocked }
  const preselected = params.get('products')?.split(',') ?? []
  // Lines from ?products= appear once the product list has loaded.
  const [lines, setLines] = useState<Line[]>()
  const shown =
    lines ??
    (products.data ? products.data.filter((p) => preselected.includes(p.id)).map(newLine) : [])
  const [supplierId, setSupplierId] = useState('')
  const [method, setMethod] = useState<PaymentMethod>('CASH')
  const [accountId, setAccountId] = useState('')
  const [note, setNote] = useState('')
  const [picking, setPicking] = useState(false)
  const [localError, setLocalError] = useState<Partial<Record<string, string>>>({})
  // One id per receipt: a retry after a lost answer sends the same id, so the
  // server returns the receipt it already has instead of receiving twice (Q7).
  const [id] = useState(uuidv7)
  const create = useCreateReceipt(storeId)
  const accounts = usePaymentAccounts(storeId)
  const error = (field: string) => localError[field] ?? fieldError(create.error, field)

  const total = shown.reduce((sum, l) => sum + lineAmount(l), 0)

  function update(i: number, change: Partial<Line>) {
    setLines(shown.map((l, j) => (j === i ? { ...l, ...change } : l)))
  }

  function submit() {
    const problems: Record<string, string> = {}
    const body: PurchaseReceiptInput = { id, paymentMethod: method, lines: [] }
    shown.forEach((l, i) => {
      if (l.serial) {
        if (l.units.length === 0) problems[lineField(i, 'serials')] = 'Quét hoặc gõ ít nhất một máy'
        const serials = l.units.map((u, j) => {
          const unitCost = parseMoneyInput(u.unitCost)
          if (unitCost === undefined)
            problems[lineField(i, `serials[${String(j)}].unitCost`)] = 'Nhập giá nhập bằng số'
          return { serial: u.serial, unitCost: unitCost ?? 0 }
        })
        body.lines.push({ productId: l.productId, serials })
        return
      }
      const quantity = parseQuantityInput(l.quantity)
      const lineTotal = parseMoneyInput(l.lineTotal)
      if (quantity === undefined)
        problems[lineField(i, 'quantity')] = 'Nhập số lượng, ví dụ 1000 hoặc 2,5'
      if (lineTotal === undefined) problems[lineField(i, 'lineTotal')] = 'Nhập thành tiền bằng số'
      if (quantity !== undefined && lineTotal !== undefined) {
        body.lines.push({ productId: l.productId, quantity, lineTotal })
      }
    })
    if (shown.length === 0) problems.lines = 'Thêm ít nhất một sản phẩm'
    setLocalError(problems)
    if (Object.keys(problems).length > 0) return
    if (supplierId) body.supplierId = supplierId
    if (note.trim()) body.note = note
    if (method !== 'CASH' && accountId) body.paymentAccountId = accountId
    create.mutate(body, {
      onSuccess: (r) => {
        void navigate(`/stores/${storeId}/receipts/${r.id}`, { replace: true })
      },
    })
  }

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">Nhập hàng</h1>
      <SupplierPicker storeId={storeId} value={supplierId} onChange={setSupplierId} />
      <ul className="flex flex-col gap-3">
        {shown.map((l, i) => {
          if (l.serial) {
            return (
              <li key={l.productId} className="flex flex-col gap-2 rounded-xl border p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-medium">{l.name}</span>
                  <Button
                    variant="ghost"
                    className="size-11"
                    aria-label={`Bỏ ${l.name}`}
                    onClick={() => {
                      setLines(shown.filter((_, j) => j !== i))
                    }}
                  >
                    <X aria-hidden />
                  </Button>
                </div>
                {(error(lineField(i, 'productId')) ?? error(lineField(i, 'serials'))) && (
                  <p className="text-destructive text-sm">
                    {error(lineField(i, 'productId')) ?? error(lineField(i, 'serials'))}
                  </p>
                )}
                <SerialLineEditor
                  storeId={storeId}
                  units={l.units}
                  onChange={(units) => {
                    update(i, { units })
                  }}
                  taken={(serial) => shown.some((x) => x.units.some((u) => u.serial === serial))}
                  error={(field) => error(lineField(i, field))}
                />
              </li>
            )
          }
          const q = parseQuantityInput(l.quantity)
          const t = parseMoneyInput(l.lineTotal)
          const unitCost =
            q && t !== undefined && Number(q) > 0 ? Math.round(t / Number(q)) : undefined
          return (
            <li key={l.productId} className="flex flex-col gap-2 rounded-xl border p-3">
              <div className="flex items-center justify-between gap-2">
                <span className="font-medium">{l.name}</span>
                <Button
                  variant="ghost"
                  className="size-11"
                  aria-label={`Bỏ ${l.name}`}
                  onClick={() => {
                    setLines(shown.filter((_, j) => j !== i))
                  }}
                >
                  <X aria-hidden />
                </Button>
              </div>
              {error(lineField(i, 'productId')) && (
                <p className="text-destructive text-sm">{error(lineField(i, 'productId'))}</p>
              )}
              <div className="grid grid-cols-2 gap-2">
                <Field
                  label={`Số lượng (${l.unit})`}
                  inputMode="decimal"
                  value={l.quantity}
                  error={error(lineField(i, 'quantity'))}
                  onChange={(e) => {
                    update(i, { quantity: e.target.value })
                  }}
                />
                <Field
                  label="Thành tiền"
                  inputMode="numeric"
                  value={l.lineTotal}
                  error={error(lineField(i, 'lineTotal'))}
                  onChange={(e) => {
                    update(i, { lineTotal: e.target.value })
                  }}
                />
              </div>
              {unitCost !== undefined && (
                <p className="text-muted-foreground text-sm">
                  = {formatMoney(unitCost)}/{l.unit}
                </p>
              )}
            </li>
          )
        })}
      </ul>
      {error('lines') && <p className="text-destructive text-sm">{error('lines')}</p>}
      <Button
        variant="outline"
        className="h-11"
        onClick={() => {
          setPicking(true)
        }}
      >
        <Plus aria-hidden /> Thêm sản phẩm
      </Button>
      <ProductSheet
        open={picking}
        onOpenChange={setPicking}
        products={products.data ?? []}
        exclude={shown.map((l) => l.productId)}
        onPick={(p) => {
          setLines([...shown, newLine(p)])
          setPicking(false)
        }}
      />
      <Field
        label="Ghi chú"
        hint="Không bắt buộc"
        value={note}
        onChange={(e) => {
          setNote(e.target.value)
        }}
      />
      <div className="bg-background sticky bottom-16 -mx-4 flex flex-col gap-3 border-t p-4">
        <p className="flex justify-between text-lg font-semibold">
          <span>Tổng</span>
          <span>{formatMoney(total)}</span>
        </p>
        <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Trả tiền bằng">
          {(Object.keys(paymentLabel) as PaymentMethod[]).map((m) => (
            <button
              key={m}
              type="button"
              role="radio"
              aria-checked={method === m}
              className={`h-11 rounded-lg border text-sm ${method === m ? 'border-primary ring-primary ring-2' : ''}`}
              onClick={() => {
                setMethod(m)
                setAccountId('')
              }}
            >
              {paymentLabel[m]}
            </button>
          ))}
        </div>
        {method !== 'CASH' && (accounts.data?.some((a) => a.method === method) ?? false) && (
          <SelectField
            label="Tài khoản trả"
            value={accountId}
            error={error('paymentAccountId')}
            onChange={(e) => {
              setAccountId(e.target.value)
            }}
          >
            <option value="">Không chọn</option>
            {accounts.data
              ?.filter((a) => a.method === method)
              .map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name} ··{a.last4}
                </option>
              ))}
          </SelectField>
        )}
        <FormError message={formError(create.error)} />
        <Button className="h-11 text-base" disabled={create.isPending} onClick={submit}>
          {create.isPending ? 'Đang lưu…' : 'Lưu phiếu nhập'}
        </Button>
      </div>
    </section>
  )
}

function newLine(p: Product): Line {
  return {
    productId: p.id,
    name: p.name,
    unit: p.unit,
    quantity: '',
    lineTotal: '',
    serial: p.stockTracking === 'SERIAL',
    units: [],
  }
}

/** Supplier select, or a quick new one with name and phone (UC-12 step 1). */
function SupplierPicker(props: { storeId: string; value: string; onChange: (id: string) => void }) {
  const suppliers = useSuppliers(props.storeId)
  const create = useCreateSupplier(props.storeId)
  const [adding, setAdding] = useState(false)
  const [form, setForm] = useState({ name: '', phone: '' })
  if (adding) {
    return (
      <div className="flex flex-col gap-2 rounded-xl border p-3">
        <Field
          label="Tên nhà cung cấp"
          value={form.name}
          error={fieldError(create.error, 'name')}
          onChange={(e) => {
            setForm({ ...form, name: e.target.value })
          }}
        />
        <Field
          label="Số điện thoại"
          inputMode="tel"
          hint="Không bắt buộc"
          value={form.phone}
          error={fieldError(create.error, 'phone')}
          onChange={(e) => {
            setForm({ ...form, phone: e.target.value })
          }}
        />
        <FormError message={formError(create.error)} />
        <div className="grid grid-cols-2 gap-2">
          <Button
            variant="outline"
            className="h-11"
            onClick={() => {
              setAdding(false)
            }}
          >
            Hủy
          </Button>
          <Button
            className="h-11"
            disabled={create.isPending}
            onClick={() => {
              create.mutate(form.phone.trim() ? form : { name: form.name }, {
                onSuccess: (s) => {
                  props.onChange(s.id)
                  setAdding(false)
                },
              })
            }}
          >
            Lưu nhà cung cấp
          </Button>
        </div>
      </div>
    )
  }
  return (
    <div className="flex items-end gap-2">
      <div className="flex-1">
        <SelectField
          label="Nhà cung cấp"
          value={props.value}
          onChange={(e) => {
            props.onChange(e.target.value)
          }}
        >
          <option value="">Không ghi</option>
          {suppliers.data?.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </SelectField>
      </div>
      <Button
        variant="outline"
        className="h-11"
        onClick={() => {
          setAdding(true)
        }}
      >
        + Thêm
      </Button>
    </div>
  )
}

/** Bottom sheet to find a product by name; accents and case do not matter. */
function ProductSheet(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
  products: Product[]
  exclude: string[]
  onPick: (p: Product) => void
}) {
  const [q, setQ] = useState('')
  const key = (s: string) =>
    s.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase()
  const found = props.products.filter(
    (p) =>
      p.status === 'ACTIVE' && !props.exclude.includes(p.id) && key(p.name).includes(key(q.trim())),
  )
  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent side="bottom" className="max-h-[85dvh]">
        <SheetHeader>
          <SheetTitle>Chọn sản phẩm</SheetTitle>
        </SheetHeader>
        <div className="relative px-4">
          <Search className="text-muted-foreground absolute top-3.5 left-7 size-4" aria-hidden />
          <Input
            type="search"
            aria-label="Tìm sản phẩm"
            className="h-11 pl-9 text-base"
            value={q}
            onChange={(e) => {
              setQ(e.target.value)
            }}
          />
        </div>
        <ul className="flex flex-col overflow-y-auto px-2 pb-4">
          {found.map((p) => (
            <li key={p.id}>
              <button
                type="button"
                className="hover:bg-muted flex min-h-11 w-full items-center justify-between rounded-md px-2 text-left"
                onClick={() => {
                  props.onPick(p)
                  setQ('')
                }}
              >
                <span>{p.name}</span>
                <span className="text-muted-foreground text-sm">{p.unit}</span>
              </button>
            </li>
          ))}
          {found.length === 0 && (
            <li className="text-muted-foreground p-2">
              Không có sản phẩm theo dõi số lượng nào khớp.
            </li>
          )}
        </ul>
      </SheetContent>
    </Sheet>
  )
}
