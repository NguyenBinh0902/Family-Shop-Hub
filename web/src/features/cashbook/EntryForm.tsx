import { useState } from 'react'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import type { CollectionMethod } from '@/features/customers/api'
import { usePaymentAccounts } from '@/features/inventory/api'
import { payLabel } from '@/features/sales/labels'
import { ApiError } from '@/lib/api/client'
import { todayInVietnam } from '@/lib/format/format'
import { uuidv7 } from '@/lib/id'
import { parseMoneyInput } from '@/lib/quantity'
import { charCount } from '@/lib/text'

import { useCreateCashEntry, type CashCategory, type CashDirection, type CashEntry } from './api'
import { categoryLabel, directionLabel, manualCategories } from './labels'

const methods = ['CASH', 'BANK_TRANSFER', 'EWALLET'] as const satisfies readonly CollectionMethod[]

/**
 * A hand-written income or expense (UC-26, Q11): direction, category,
 * amount, how it was paid and the day, today or earlier. Written once;
 * a mistake is fixed with an adjustment (BR-23).
 */
export function EntryForm(props: { storeId: string; onDone: (e: CashEntry) => void }) {
  const create = useCreateCashEntry(props.storeId)
  const accounts = usePaymentAccounts(props.storeId)
  const today = todayInVietnam()
  const [direction, setDirection] = useState<CashDirection>('EXPENSE')
  const [category, setCategory] = useState<CashCategory>('RENT')
  const [amount, setAmount] = useState('')
  const [method, setMethod] = useState<CollectionMethod>('CASH')
  const [accountId, setAccountId] = useState('')
  const [occurredOn, setOccurredOn] = useState(today)
  const [note, setNote] = useState('')
  const [local, setLocal] = useState<Partial<Record<string, string>>>({})
  // Kept while the network fails (BR-17), new once the server has answered.
  const [id, setId] = useState(uuidv7)
  const error = (f: string) => local[f] ?? fieldError(create.error, f)
  const own = (accounts.data ?? []).filter((a) => a.method === method)

  function chooseMethod(m: CollectionMethod) {
    setMethod(m)
    const mine = (accounts.data ?? []).filter((a) => a.method === m)
    setAccountId(mine.length === 1 ? mine[0].id : '')
  }

  function submit() {
    const value = parseMoneyInput(amount)
    const problems: Record<string, string> = {}
    if (value === undefined || value <= 0) problems.amount = 'Nhập số tiền'
    if (!occurredOn) problems.occurredOn = 'Chọn ngày'
    else if (occurredOn > today) problems.occurredOn = 'Không ghi phiếu cho ngày chưa tới'
    if (method !== 'CASH' && own.length > 1 && !accountId) problems.accountId = 'Chọn tài khoản'
    if (charCount(note.trim()) > 500) problems.note = 'Ghi chú dài quá 500 ký tự'
    setLocal(problems)
    if (value === undefined || Object.keys(problems).length > 0) return
    create.mutate(
      {
        id,
        direction,
        category,
        amount: value,
        method,
        occurredOn,
        note: note.trim() || undefined,
        accountId: method !== 'CASH' && accountId ? accountId : undefined,
      },
      {
        onSuccess: props.onDone,
        onError: (err) => {
          if (err instanceof ApiError) setId(uuidv7())
        },
      },
    )
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="grid grid-cols-2 gap-1" role="radiogroup" aria-label="Thu hay chi">
        {(['EXPENSE', 'INCOME'] as const).map((d) => (
          <button
            key={d}
            type="button"
            role="radio"
            aria-checked={direction === d}
            className={`h-11 rounded-lg border ${direction === d ? 'border-primary ring-primary ring-2' : ''}`}
            onClick={() => {
              setDirection(d)
              setCategory(manualCategories[d][0])
            }}
          >
            {directionLabel[d]}
          </button>
        ))}
      </div>
      <SelectField
        label="Danh mục"
        value={category}
        error={error('category')}
        onChange={(e) => {
          setCategory(e.target.value as CashCategory)
        }}
      >
        {manualCategories[direction].map((c) => (
          <option key={c} value={c}>
            {categoryLabel[c]}
          </option>
        ))}
      </SelectField>
      <Field
        label="Số tiền"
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
              chooseMethod(m)
            }}
          >
            {payLabel[m]}
          </button>
        ))}
      </div>
      {method !== 'CASH' && own.length > 1 && (
        <SelectField
          label="Tài khoản"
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
          {own[0].name} ··{own[0].last4}
        </p>
      )}
      <Field
        label="Ngày"
        type="date"
        max={today}
        value={occurredOn}
        error={error('occurredOn')}
        onChange={(e) => {
          setOccurredOn(e.target.value)
        }}
      />
      <Field
        label="Ghi chú"
        hint="Không bắt buộc"
        value={note}
        error={error('note')}
        onChange={(e) => {
          setNote(e.target.value)
        }}
      />
      <FormError message={formError(create.error)} />
      <Button className="h-12 text-base" disabled={create.isPending} onClick={submit}>
        {create.isPending ? 'Đang lưu…' : `Ghi phiếu ${directionLabel[direction].toLowerCase()}`}
      </Button>
    </div>
  )
}
