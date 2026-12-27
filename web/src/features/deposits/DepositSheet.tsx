import { UserRound } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import type { CollectionMethod } from '@/features/customers/api'
import { CustomerPicker, type PickedCustomer } from '@/features/customers/CustomerPicker'
import { usePaymentAccounts } from '@/features/inventory/api'
import { payLabel } from '@/features/sales/labels'
import { ApiError } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { uuidv7 } from '@/lib/id'
import { parseMoneyInput } from '@/lib/quantity'

import { useCreateDeposit } from './api'

const methods = ['CASH', 'BANK_TRANSFER', 'EWALLET'] as const satisfies readonly CollectionMethod[]

/**
 * Take a deposit on one phone (UC-19, M6 plan Q4): the customer, required,
 * found or added; at most the price; how it was paid and where. Then the
 * deposit receipt.
 */
export function DepositSheet(props: {
  storeId: string
  product: { name: string; sellPrice: number }
  unit: { id: string; serial: string }
  onClose: () => void
}) {
  const navigate = useNavigate()
  const create = useCreateDeposit(props.storeId)
  const accounts = usePaymentAccounts(props.storeId)
  const [customer, setCustomer] = useState<PickedCustomer>()
  const [picking, setPicking] = useState(false)
  const [amount, setAmount] = useState('')
  const [method, setMethod] = useState<CollectionMethod>('CASH')
  const [accountId, setAccountId] = useState('')
  const [local, setLocal] = useState<Partial<Record<string, string>>>({})
  // Kept while the network fails (BR-17), new once the server has answered.
  const [id, setId] = useState(uuidv7)
  const error = (f: string) => local[f] ?? fieldError(create.error, f)
  const own = (accounts.data ?? []).filter((a) => a.method === method)

  function submit() {
    const value = parseMoneyInput(amount)
    const problems: Record<string, string> = {}
    if (!customer) problems.customerId = 'Nhận cọc phải chọn khách'
    if (value === undefined || value <= 0) problems.amount = 'Nhập số tiền cọc'
    else if (value > props.product.sellPrice)
      problems.amount = `Tiền cọc không quá giá bán ${formatMoney(props.product.sellPrice)}`
    if (method !== 'CASH' && own.length > 1 && !accountId)
      problems.accountId = 'Chọn tài khoản nhận'
    setLocal(problems)
    if (!customer || value === undefined || Object.keys(problems).length > 0) return
    create.mutate(
      {
        id,
        customerId: customer.id,
        serialUnitId: props.unit.id,
        amount: value,
        method,
        ...(method !== 'CASH' && accountId ? { accountId } : {}),
      },
      {
        onSuccess: (d) => {
          void navigate(`/stores/${props.storeId}/deposits/${d.id}`)
        },
        onError: (err) => {
          if (err instanceof ApiError) setId(uuidv7())
        },
      },
    )
  }

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom" className="max-h-dvh sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>Nhận cọc</SheetTitle>
        </SheetHeader>
        <div className="flex flex-col gap-3 overflow-y-auto px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          <p className="text-sm">
            <span className="font-medium">{props.product.name}</span> · IMEI{' '}
            <span className="font-mono">{props.unit.serial}</span> · giá{' '}
            {formatMoney(props.product.sellPrice)}
          </p>
          <button
            type="button"
            className="flex min-h-12 items-center gap-2 rounded-xl border px-3 text-left"
            onClick={() => {
              setPicking(true)
            }}
          >
            <UserRound className="size-5 shrink-0" aria-hidden />
            {customer ? (
              <span className="flex flex-col">
                <span className="font-medium">{customer.name}</span>
                <span className="text-muted-foreground text-xs">
                  {customer.phone ?? 'Không có SĐT'}
                </span>
              </span>
            ) : (
              <span>
                Khách hàng: <span className="text-primary font-medium">+ Chọn khách</span>
              </span>
            )}
          </button>
          {error('customerId') && <p className="text-destructive text-sm">{error('customerId')}</p>}
          <Field
            label="Tiền cọc"
            inputMode="numeric"
            value={amount}
            error={error('amount')}
            onChange={(e) => {
              setAmount(e.target.value)
            }}
          />
          <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Hình thức">
            {methods.map((m) => (
              <button
                key={m}
                type="button"
                role="radio"
                aria-checked={method === m}
                className={`h-11 rounded-lg border text-xs ${method === m ? 'border-primary ring-primary ring-2' : ''}`}
                onClick={() => {
                  setMethod(m)
                  const mine = (accounts.data ?? []).filter((a) => a.method === m)
                  setAccountId(mine.length === 1 ? mine[0].id : '')
                }}
              >
                {payLabel[m]}
              </button>
            ))}
          </div>
          {method !== 'CASH' && own.length > 1 && (
            <SelectField
              label="Tài khoản nhận"
              value={accountId}
              error={error('accountId')}
              onChange={(e) => {
                setAccountId(e.target.value)
              }}
            >
              <option value="">Chọn tài khoản</option>
              {own.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name} ··{a.last4}
                </option>
              ))}
            </SelectField>
          )}
          {method !== 'CASH' && own.length === 1 && (
            <p className="text-muted-foreground text-sm">
              Vào {own[0].name} ··{own[0].last4}
            </p>
          )}
          <FormError message={formError(create.error)} />
          <Button className="h-12 text-base" disabled={create.isPending} onClick={submit}>
            {create.isPending
              ? 'Đang gửi…'
              : `Nhận cọc ${formatMoney(parseMoneyInput(amount) ?? 0)}`}
          </Button>
        </div>
        {/* Inside the content: clicks in the picker are not "outside" this sheet. */}
        <CustomerPicker
          storeId={props.storeId}
          open={picking}
          onOpenChange={setPicking}
          onPick={(c) => {
            setCustomer(c)
            setLocal({ ...local, customerId: undefined })
          }}
        />
      </SheetContent>
    </Sheet>
  )
}
