import { useState } from 'react'
import { Link, useParams } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import type { CollectionMethod } from '@/features/customers/api'
import { usePaymentAccounts } from '@/features/inventory/api'
import { payLabel } from '@/features/sales/labels'
import { ReceiptActions } from '@/features/sales/ReceiptActions'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { formatDateTime, formatMoney } from '@/lib/format/format'
import { can } from '@/lib/permissions'
import { charCount } from '@/lib/text'

import { useCancelDeposit, useDeposit, type Deposit } from './api'
import { depositStatusLabel } from './labels'
import { depositReceipt } from './receipt'

const methods = ['CASH', 'BANK_TRANSFER', 'EWALLET'] as const satisfies readonly CollectionMethod[]

/**
 * A deposit (UC-19): who holds which phone, with In · Chia sẻ of its
 * receipt; "Bán" sells the phone from it at the till; managers cancel it.
 */
export function DepositPage() {
  const { storeId = '', depositId = '' } = useParams()
  const store = useStore(storeId)
  const deposit = useDeposit(storeId, depositId)
  const [cancelling, setCancelling] = useState(false)
  if (deposit.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (deposit.isError) return <p className="text-destructive p-4">{errorMessage(deposit.error)}</p>
  const d = deposit.data
  const active = d.status === 'ACTIVE' && store.data?.status === 'ACTIVE'
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <div>
        <p className="text-muted-foreground text-sm">Phiếu cọc · {depositStatusLabel[d.status]}</p>
        <h1 className="text-xl font-semibold">{d.customer.name}</h1>
        <p className="text-3xl font-bold">{formatMoney(d.amount)}</p>
      </div>
      <dl className="flex flex-col gap-1 rounded-xl border p-3 text-sm">
        <Row label="Máy">
          {d.productName} · <span className="font-mono">{d.serial}</span>
        </Row>
        <Row label="Giá bán">{formatMoney(d.sellPrice)}</Row>
        <Row label="Hình thức">
          {payLabel[d.method]}
          {d.accountName && ` · ${d.accountName} ··${d.accountLast4 ?? ''}`}
        </Row>
        <Row label="Người nhận">
          {d.createdByName} · {formatDateTime(d.createdAt)}
        </Row>
        {d.customer.phone && <Row label="SĐT khách">{d.customer.phone}</Row>}
      </dl>
      {d.appliedOrderId && (
        <Button asChild variant="outline" className="h-11">
          <Link to={`/stores/${storeId}/orders/${d.appliedOrderId}`}>
            Đã trừ vào đơn {d.appliedOrderNumber}
          </Link>
        </Button>
      )}
      {d.cancel && (
        <div className="border-destructive/40 rounded-xl border p-3 text-sm" role="status">
          <p className="text-destructive font-semibold">ĐÃ HỦY</p>
          <p>
            {formatDateTime(d.cancel.cancelledAt)} · {d.cancel.cancelledByName}
          </p>
          <p>
            {d.cancel.mode === 'REFUND'
              ? `Hoàn ${formatMoney(d.amount)} · ${payLabel[d.cancel.refundMethod ?? 'CASH']}${d.cancel.refundAccountName ? ` · ${d.cancel.refundAccountName}` : ''}`
              : 'Giữ tiền cọc'}
          </p>
          <p>Lý do: {d.cancel.reason}</p>
        </div>
      )}
      <ReceiptActions receipt={depositReceipt(d)} showPaper />
      {active && (
        <Button asChild className="h-12 text-base">
          <Link to={`/stores/${storeId}/pos?deposit=${d.id}`}>Bán máy này</Link>
        </Button>
      )}
      {active && store.data && can(store.data.role, 'deposit.cancel') && (
        <Button
          variant="outline"
          className="text-destructive h-11"
          onClick={() => {
            setCancelling(true)
          }}
        >
          Hủy cọc
        </Button>
      )}
      {cancelling && (
        <CancelSheet
          storeId={storeId}
          deposit={d}
          onClose={() => {
            setCancelling(false)
          }}
        />
      )}
    </section>
  )
}

function Row(props: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex justify-between gap-3">
      <dt className="text-muted-foreground">{props.label}</dt>
      <dd className="text-right">{props.children}</dd>
    </div>
  )
}

/**
 * Cancel a deposit (UC-19): give the whole amount back, by default as it
 * came in and changeable (M6 plan Q5), or keep it; a reason is required.
 */
function CancelSheet(props: { storeId: string; deposit: Deposit; onClose: () => void }) {
  const d = props.deposit
  const cancel = useCancelDeposit(props.storeId, d.id)
  const accounts = usePaymentAccounts(props.storeId)
  const [mode, setMode] = useState<'REFUND' | 'FORFEIT'>('REFUND')
  const [method, setMethod] = useState<CollectionMethod>(d.method)
  const [accountId, setAccountId] = useState(d.accountId ?? '')
  const [reason, setReason] = useState('')
  const [local, setLocal] = useState<Partial<Record<string, string>>>({})
  const error = (f: string) => local[f] ?? fieldError(cancel.error, f)
  const own = (accounts.data ?? []).filter((a) => a.method === method)

  function submit() {
    const problems: Record<string, string> = {}
    const n = charCount(reason.trim())
    if (n === 0) problems.reason = 'Nhập lý do hủy cọc'
    else if (n > 500) problems.reason = 'Lý do dài quá 500 ký tự'
    if (mode === 'REFUND' && method !== 'CASH' && own.length > 1 && !accountId)
      problems.refundAccountId = 'Chọn tài khoản hoàn tiền'
    setLocal(problems)
    if (Object.keys(problems).length > 0) return
    cancel.mutate(
      mode === 'REFUND'
        ? {
            mode,
            reason: reason.trim(),
            refundMethod: method,
            ...(method !== 'CASH' && accountId ? { refundAccountId: accountId } : {}),
          }
        : { mode, reason: reason.trim() },
      { onSuccess: props.onClose },
    )
  }

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom">
        <SheetHeader>
          <SheetTitle>Hủy cọc {d.customer.name}?</SheetTitle>
        </SheetHeader>
        <div className="flex flex-col gap-3 px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          <p className="text-muted-foreground text-sm">
            Máy {d.serial} trở lại kho. Phiếu đã hủy không mở lại được.
          </p>
          <div className="grid grid-cols-2 gap-1" role="radiogroup" aria-label="Tiền cọc">
            {(['REFUND', 'FORFEIT'] as const).map((m) => (
              <button
                key={m}
                type="button"
                role="radio"
                aria-checked={mode === m}
                className={`h-11 rounded-lg border text-sm ${mode === m ? 'border-primary ring-primary ring-2' : ''}`}
                onClick={() => {
                  setMode(m)
                }}
              >
                {m === 'REFUND' ? `Hoàn ${formatMoney(d.amount)}` : 'Giữ tiền cọc'}
              </button>
            ))}
          </div>
          {mode === 'REFUND' && (
            <>
              <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Hoàn bằng">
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
                      setAccountId(
                        m === d.method && d.accountId
                          ? d.accountId
                          : mine.length === 1
                            ? mine[0].id
                            : '',
                      )
                    }}
                  >
                    {payLabel[m]}
                  </button>
                ))}
              </div>
              {method !== 'CASH' && own.length > 0 && (
                <SelectField
                  label="Tài khoản hoàn tiền"
                  value={accountId}
                  error={error('refundAccountId')}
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
            </>
          )}
          <Field
            label="Lý do"
            value={reason}
            error={error('reason')}
            onChange={(e) => {
              setReason(e.target.value)
            }}
          />
          <FormError message={formError(cancel.error)} />
          <Button
            variant="destructive"
            className="h-12 text-base"
            disabled={cancel.isPending}
            onClick={submit}
          >
            {cancel.isPending ? 'Đang hủy…' : 'Hủy cọc'}
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}
