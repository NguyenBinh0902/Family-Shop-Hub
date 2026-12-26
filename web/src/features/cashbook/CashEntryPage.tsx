import { useState } from 'react'
import { Link, useParams } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { payLabel } from '@/features/sales/labels'
import { useStore } from '@/features/stores/api'
import { ApiError, errorMessage } from '@/lib/api/client'
import { formatDateTime, formatMoney } from '@/lib/format/format'
import { uuidv7 } from '@/lib/id'
import { parseMoneyInput } from '@/lib/quantity'
import { charCount } from '@/lib/text'

import { useAdjustCashEntry, useCashEntry } from './api'
import { categoryLabel, directionLabel, formatDay, sourcePath } from './labels'

/**
 * A cash entry as written, never changed (BR-23), with its adjustments
 * and the total after them; a hand-written original can be adjusted (Q4).
 * A system entry links to the document it comes from (Q12).
 */
export function CashEntryPage() {
  const { storeId = '', entryId = '' } = useParams()
  const store = useStore(storeId)
  const detail = useCashEntry(storeId, entryId)
  const [adjusting, setAdjusting] = useState(false)
  if (detail.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (detail.isError) return <p className="text-destructive p-4">{errorMessage(detail.error)}</p>
  const { entry: e, adjustments, total, adjustable } = detail.data
  const source = sourcePath(storeId, e)
  const canAdjust = adjustable && store.data?.status === 'ACTIVE'
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <div>
        <p className="text-muted-foreground text-sm">
          {e.adjustsEntryId
            ? 'Phiếu điều chỉnh'
            : `Phiếu ${directionLabel[e.direction].toLowerCase()}`}
          {e.source === 'SYSTEM' && ' · tự ghi từ chứng từ'}
        </p>
        <h1 className="text-xl font-semibold">{categoryLabel[e.category]}</h1>
        <p className="text-3xl font-bold">{formatMoney(e.amount)}</p>
      </div>
      <dl className="flex flex-col gap-1 rounded-xl border p-3 text-sm">
        <div className="flex justify-between gap-3">
          <dt className="text-muted-foreground">Ngày</dt>
          <dd>{formatDay(e.occurredOn)}</dd>
        </div>
        <div className="flex justify-between gap-3">
          <dt className="text-muted-foreground">Hình thức</dt>
          <dd>
            {payLabel[e.method]}
            {e.accountName && ` · ${e.accountName} ··${e.accountLast4 ?? ''}`}
          </dd>
        </div>
        <div className="flex justify-between gap-3">
          <dt className="text-muted-foreground">Người ghi</dt>
          <dd>
            {e.createdByName} · {formatDateTime(e.createdAt)}
          </dd>
        </div>
        {e.note && (
          <div className="flex justify-between gap-3">
            <dt className="text-muted-foreground">{e.adjustsEntryId ? 'Lý do' : 'Ghi chú'}</dt>
            <dd className="text-right">{e.note}</dd>
          </div>
        )}
      </dl>
      {source && (
        <Button asChild variant="outline" className="h-11">
          <Link to={source.to}>{source.label}</Link>
        </Button>
      )}
      {e.adjustsEntryId && (
        <Button asChild variant="outline" className="h-11">
          <Link to={`/stores/${storeId}/cashbook/${e.adjustsEntryId}`}>Xem phiếu gốc</Link>
        </Button>
      )}

      {adjustments.length > 0 && (
        <div className="flex flex-col gap-2">
          <h2 className="font-semibold">Các lần điều chỉnh</h2>
          <ul className="flex flex-col divide-y rounded-xl border">
            {adjustments.map((a) => (
              <li key={a.id}>
                <Link
                  to={`/stores/${storeId}/cashbook/${a.id}`}
                  className="hover:bg-muted flex min-h-14 items-center justify-between gap-3 px-3 py-2"
                >
                  <span className="flex min-w-0 flex-col">
                    <span className="font-medium">{a.note}</span>
                    <span className="text-muted-foreground text-sm">
                      {formatDay(a.occurredOn)} · {a.createdByName}
                    </span>
                  </span>
                  <span className="shrink-0 font-semibold">
                    {a.amount > 0 ? '+' : '−'}
                    {formatMoney(Math.abs(a.amount))}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
          <p className="flex justify-between text-lg font-semibold">
            <span>Sau điều chỉnh</span>
            <span>{formatMoney(total)}</span>
          </p>
        </div>
      )}
      {canAdjust && (
        <Button
          variant="outline"
          className="h-11"
          onClick={() => {
            setAdjusting(true)
          }}
        >
          Điều chỉnh
        </Button>
      )}
      {canAdjust && (
        <AdjustSheet
          storeId={storeId}
          entryId={e.id}
          total={total}
          open={adjusting}
          onOpenChange={setAdjusting}
        />
      )}
    </section>
  )
}

/**
 * Q4: a signed difference and a reason. Lowering is capped at what the
 * entry is now: down to 0 cancels it, never below.
 */
function AdjustSheet(props: {
  storeId: string
  entryId: string
  total: number
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const adjust = useAdjustCashEntry(props.storeId, props.entryId)
  const [sign, setSign] = useState<1 | -1>(-1)
  const [amount, setAmount] = useState('')
  const [reason, setReason] = useState('')
  const [local, setLocal] = useState<Partial<Record<string, string>>>({})
  const [id, setId] = useState(uuidv7)
  const error = (f: string) => local[f] ?? fieldError(adjust.error, f)
  const value = parseMoneyInput(amount) ?? 0

  function submit() {
    const problems: Record<string, string> = {}
    if (value <= 0) problems.amount = 'Nhập số tiền chênh lệch'
    else if (sign < 0 && value > props.total)
      problems.amount = `Chỉ giảm được tối đa ${formatMoney(props.total)}`
    const n = charCount(reason.trim())
    if (n === 0) problems.reason = 'Nhập lý do điều chỉnh'
    else if (n > 500) problems.reason = 'Lý do dài quá 500 ký tự'
    setLocal(problems)
    if (Object.keys(problems).length > 0) return
    adjust.mutate(
      { id, amount: sign * value, reason: reason.trim() },
      {
        onSuccess: () => {
          props.onOpenChange(false)
          setAmount('')
          setReason('')
          setId(uuidv7())
        },
        onError: (err) => {
          if (err instanceof ApiError) setId(uuidv7())
        },
      },
    )
  }

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent side="bottom">
        <SheetHeader>
          <SheetTitle>Điều chỉnh phiếu</SheetTitle>
        </SheetHeader>
        <div className="flex flex-col gap-3 px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          <p className="text-muted-foreground text-sm">
            Phiếu gốc giữ nguyên; lần điều chỉnh được ghi thêm vào hôm nay. Hiện tại:{' '}
            <b className="text-foreground">{formatMoney(props.total)}</b>.
          </p>
          <div className="grid grid-cols-2 gap-1" role="radiogroup" aria-label="Tăng hay giảm">
            {([-1, 1] as const).map((s) => (
              <button
                key={s}
                type="button"
                role="radio"
                aria-checked={sign === s}
                className={`h-11 rounded-lg border ${sign === s ? 'border-primary ring-primary ring-2' : ''}`}
                onClick={() => {
                  setSign(s)
                }}
              >
                {s < 0 ? 'Giảm bớt' : 'Tăng thêm'}
              </button>
            ))}
          </div>
          <Field
            label="Số tiền chênh lệch"
            inputMode="numeric"
            value={amount}
            error={error('amount')}
            onChange={(e) => {
              setAmount(e.target.value)
            }}
          />
          <Field
            label="Lý do"
            value={reason}
            error={error('reason')}
            onChange={(e) => {
              setReason(e.target.value)
            }}
          />
          {value > 0 && (
            <p className="text-sm">
              Sau điều chỉnh: <b>{formatMoney(props.total + sign * value)}</b>
            </p>
          )}
          <FormError message={formError(adjust.error)} />
          <Button className="h-12 text-base" disabled={adjust.isPending} onClick={submit}>
            {adjust.isPending ? 'Đang lưu…' : 'Lưu điều chỉnh'}
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}
