import { useState } from 'react'
import { useNavigate } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { usePaymentAccounts } from '@/features/inventory/api'
import { payLabel } from '@/features/sales/labels'
import { ApiError } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { uuidv7 } from '@/lib/id'
import { parseMoneyInput } from '@/lib/quantity'
import { charCount } from '@/lib/text'

import { useCollectDebt, type CollectionMethod, type DebtCollectionInput } from './api'

const methods = ['CASH', 'BANK_TRANSFER', 'EWALLET'] as const satisfies readonly CollectionMethod[]

/**
 * Collect a debt (UC-24): an amount up to what the customer owes here
 * ("Thu hết" fills it), how it was paid and into which account (M4 Q4).
 * The server pays the oldest debts first (BR-22). Then the receipt.
 */
export function CollectSheet(props: {
  storeId: string
  customer: { id: string; name: string }
  debt: number
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const navigate = useNavigate()
  const collect = useCollectDebt(props.storeId)
  const accounts = usePaymentAccounts(props.storeId)
  const [amount, setAmount] = useState('')
  const [method, setMethod] = useState<CollectionMethod>('CASH')
  const [accountId, setAccountId] = useState('')
  const [note, setNote] = useState('')
  const [local, setLocal] = useState<Partial<Record<string, string>>>({})
  // One id per collection, kept while the network fails (BR-17), new once
  // the server has answered with an error, so a corrected form is new.
  const [id, setId] = useState(uuidv7)
  const error = (f: string) => local[f] ?? fieldError(collect.error, f)
  const own = (accounts.data ?? []).filter((a) => a.method === method)
  // BR-22: more than owed here; the server says how much is left.
  const tooMuch =
    collect.error instanceof ApiError && collect.error.code === 'BR-22'
      ? collect.error.message
      : undefined

  function choose(m: CollectionMethod) {
    setMethod(m)
    const mine = (accounts.data ?? []).filter((a) => a.method === m)
    setAccountId(mine.length === 1 ? mine[0].id : '')
  }

  function submit() {
    const value = parseMoneyInput(amount)
    const problems: Record<string, string> = {}
    if (value === undefined || value <= 0) problems.amount = 'Nhập số tiền thu'
    else if (value > props.debt) problems.amount = `Khách chỉ còn nợ ${formatMoney(props.debt)}`
    if (method !== 'CASH' && own.length > 1 && !accountId)
      problems.accountId = 'Chọn tài khoản nhận'
    if (charCount(note.trim()) > 500) problems.note = 'Ghi chú dài quá 500 ký tự'
    setLocal(problems)
    if (value === undefined || Object.keys(problems).length > 0) return
    const body: DebtCollectionInput = { id, customerId: props.customer.id, amount: value, method }
    if (method !== 'CASH' && accountId) body.accountId = accountId
    if (note.trim()) body.note = note.trim()
    collect.mutate(body, {
      onSuccess: (c) => {
        void navigate(`/stores/${props.storeId}/debt-collections/${c.id}`)
      },
      onError: (err) => {
        if (err instanceof ApiError) setId(uuidv7())
      },
    })
  }

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent side="bottom" className="max-h-dvh sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>Thu nợ {props.customer.name}</SheetTitle>
        </SheetHeader>
        <div className="flex flex-col gap-3 overflow-y-auto px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          <p className="text-muted-foreground text-sm">
            Đang nợ tại cửa hàng này: <b className="text-foreground">{formatMoney(props.debt)}</b>.
            Trả các đơn cũ nhất trước.
          </p>
          <div className="flex items-end gap-2">
            <div className="flex-1">
              <Field
                label="Số tiền thu"
                inputMode="numeric"
                value={amount}
                error={error('amount') ?? tooMuch}
                onChange={(e) => {
                  setAmount(e.target.value)
                }}
              />
            </div>
            <Button
              variant="outline"
              className="mb-[1px] h-11"
              onClick={() => {
                setAmount(String(props.debt))
              }}
            >
              Thu hết
            </Button>
          </div>
          <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Hình thức">
            {methods.map((m) => (
              <button
                key={m}
                type="button"
                role="radio"
                aria-checked={method === m}
                className={`h-11 rounded-lg border text-xs ${method === m ? 'border-primary ring-primary ring-2' : ''}`}
                onClick={() => {
                  choose(m)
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
          <Field
            label="Ghi chú"
            hint="Không bắt buộc"
            value={note}
            error={error('note')}
            onChange={(e) => {
              setNote(e.target.value)
            }}
          />
          <FormError message={tooMuch ? undefined : formError(collect.error)} />
          <Button className="h-12 text-base" disabled={collect.isPending} onClick={submit}>
            {collect.isPending ? 'Đang gửi…' : `Thu ${formatMoney(parseMoneyInput(amount) ?? 0)}`}
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}
