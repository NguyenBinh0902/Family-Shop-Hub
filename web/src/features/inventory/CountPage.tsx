import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError, lineField } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useCategories } from '@/features/catalog/api'
import { ApiError } from '@/lib/api/client'
import { uuidv7 } from '@/lib/id'
import { formatQuantity, parseQuantityInput } from '@/lib/quantity'

import { useCreateCount, useStock, type StockCountInput } from './api'

/** What was typed for one product, and the stock shown when it was typed (Q6). */
type Entry = { counted: string; seen: string }

/** The count in progress. It lives only on this device until confirmed (UC-14). */
type Draft = { id: string; reason: string; entries: Partial<Record<string, Entry>> }

const draftKey = (storeId: string) => `stock-count-draft:${storeId}`

function loadDraft(storeId: string): Draft {
  try {
    const raw = localStorage.getItem(draftKey(storeId))
    if (raw) return JSON.parse(raw) as Draft
  } catch {
    // A broken draft is dropped; the count starts over.
  }
  return { id: uuidv7(), reason: '', entries: {} }
}

/** Integer thousandths, so differences of quantities are exact. */
const milli = (q: string) => Math.round(Number(q) * 1000)
const signed = (m: number) =>
  (m > 0 ? '+' : m < 0 ? '−' : '') + formatQuantity(String(Math.abs(m) / 1000))

/**
 * UC-14 (M3 layout decision): pick all products or one group, type what was
 * counted; an empty box is not counted and not sent. The draft survives a
 * reload. If stock moved meanwhile the server answers 409 STOCK_CHANGED; the
 * changed lines are marked with the new stock and confirmed again.
 */
export function CountPage() {
  const { storeId = '' } = useParams()
  const navigate = useNavigate()
  const stock = useStock(storeId, 'all')
  const categories = useCategories(storeId)
  const create = useCreateCount(storeId)
  const [draft, setDraft] = useState(() => loadDraft(storeId))
  const [group, setGroup] = useState('')
  const [changed, setChanged] = useState<Partial<Record<string, string>>>({})
  const [localError, setLocalError] = useState<Partial<Record<string, string>>>({})

  useEffect(() => {
    localStorage.setItem(draftKey(storeId), JSON.stringify(draft))
  }, [storeId, draft])

  const items = (stock.data ?? []).filter((s) =>
    group === '' ? true : group === 'none' ? !s.categoryId : s.categoryId === group,
  )
  const counted = Object.entries(draft.entries).flatMap(([id, e]): [string, Entry][] =>
    e && e.counted.trim() !== '' ? [[id, e]] : [],
  )

  // Server errors name lines by their position in what was sent.
  const sentIndex = new Map(counted.map(([id], i) => [id, i]))
  const lineError = (productId: string) => {
    const i = sentIndex.get(productId)
    if (localError[productId]) return localError[productId]
    if (i === undefined) return undefined
    return (
      fieldError(create.error, lineField(i, 'countedQty')) ??
      fieldError(create.error, lineField(i, 'productId'))
    )
  }

  function setEntry(productId: string, onHand: string, counted: string) {
    const prev = draft.entries[productId]
    setDraft({
      ...draft,
      entries: { ...draft.entries, [productId]: { counted, seen: prev?.seen ?? onHand } },
    })
  }

  function submit() {
    const problems: Record<string, string> = {}
    const body: StockCountInput = { id: draft.id, reason: draft.reason, lines: [] }
    for (const [productId, e] of counted) {
      const qty = parseQuantityInput(e.counted)
      if (qty === undefined) problems[productId] = 'Nhập số, tối đa 3 chữ số thập phân'
      else body.lines.push({ productId, countedQty: qty, expectedSystemQty: e.seen })
    }
    setLocalError(problems)
    if (Object.keys(problems).length > 0) return
    create.mutate(body, {
      onSuccess: (c) => {
        localStorage.removeItem(draftKey(storeId))
        void navigate(`/stores/${storeId}/counts/${c.id}`, { replace: true })
      },
      onError: (err) => {
        void markChanged(err, body)
      },
    })
  }

  /**
   * Q6: on 409 STOCK_CHANGED, show the new stock on the lines that moved; the
   * next confirm sends it as the stock the person has now seen.
   */
  async function markChanged(err: Error, body: StockCountInput) {
    if (!(err instanceof ApiError) || err.code !== 'STOCK_CHANGED') return
    const fresh = (await stock.refetch()).data ?? []
    const onHand = new Map(fresh.map((s) => [s.productId, s.onHand]))
    const was: Record<string, string> = {}
    const entries = { ...draft.entries }
    body.lines.forEach((l, i) => {
      if (!fieldError(err, lineField(i, 'expectedSystemQty'))) return
      was[l.productId] = l.expectedSystemQty
      entries[l.productId] = {
        counted: entries[l.productId]?.counted ?? l.countedQty,
        seen: onHand.get(l.productId) ?? l.expectedSystemQty,
      }
    })
    setChanged(was)
    setDraft({ ...draft, entries })
  }

  const conflict = create.error instanceof ApiError && create.error.code === 'STOCK_CHANGED'
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Kiểm kê</h1>
      <SelectField
        label="Đếm nhóm"
        value={group}
        onChange={(e) => {
          setGroup(e.target.value)
        }}
      >
        <option value="">Tất cả</option>
        {categories.data?.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
        <option value="none">Chưa phân nhóm</option>
      </SelectField>
      <p className="text-muted-foreground text-sm">
        Ô để trống là không đếm. Nháp được giữ trên máy này.
      </p>
      {conflict && (
        <p
          role="alert"
          className="rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950"
        >
          Tồn của {Object.keys(changed).length} sản phẩm vừa thay đổi trong lúc đếm. Xem lại các
          dòng được đánh dấu rồi xác nhận lần nữa.
        </p>
      )}
      <ul className="flex flex-col divide-y rounded-xl border">
        {items.map((s) => {
          const e = draft.entries[s.productId]
          const seen = e?.seen ?? s.onHand
          const qty = e ? parseQuantityInput(e.counted) : undefined
          const was = changed[s.productId]
          return (
            <li
              key={s.productId}
              className={`flex flex-col gap-1 px-3 py-2 ${was !== undefined ? 'bg-amber-50 dark:bg-amber-950' : ''}`}
            >
              <div className="flex items-baseline justify-between gap-2">
                <span className="font-medium">{s.name}</span>
                <span className="text-muted-foreground shrink-0 text-sm">
                  Tồn {was !== undefined && `${formatQuantity(was)} → `}
                  {formatQuantity(seen)} {s.unit}
                </span>
              </div>
              <div className="flex items-center gap-3">
                <Input
                  aria-label={`Số đếm ${s.name}`}
                  inputMode="decimal"
                  className="h-11 flex-1 text-base"
                  value={e?.counted ?? ''}
                  aria-invalid={lineError(s.productId) ? true : undefined}
                  onChange={(ev) => {
                    setEntry(s.productId, s.onHand, ev.target.value)
                  }}
                />
                <span className="w-24 shrink-0 text-right text-sm">
                  {qty === undefined ? (
                    <span className="text-muted-foreground">chưa đếm</span>
                  ) : (
                    signed(milli(qty) - milli(seen))
                  )}
                </span>
              </div>
              {lineError(s.productId) && (
                <p className="text-destructive text-sm">{lineError(s.productId)}</p>
              )}
            </li>
          )
        })}
      </ul>
      <Field
        label="Lý do"
        placeholder="Kiểm kê cuối tháng"
        value={draft.reason}
        error={fieldError(create.error, 'reason')}
        onChange={(e) => {
          setDraft({ ...draft, reason: e.target.value })
        }}
      />
      <FormError
        message={
          conflict ? undefined : (fieldError(create.error, 'lines') ?? formError(create.error))
        }
      />
      <div className="bg-background sticky bottom-16 -mx-4 flex flex-col gap-2 border-t p-4">
        <Button
          className="h-11 text-base"
          disabled={create.isPending || counted.length === 0}
          onClick={submit}
        >
          {counted.length === 0
            ? 'Chưa đếm sản phẩm nào'
            : `Xác nhận ${String(counted.length)} dòng`}
        </Button>
        {counted.length > 0 && (
          <Button
            variant="ghost"
            className="h-11"
            onClick={() => {
              if (window.confirm('Bỏ các số đã đếm?')) {
                setChanged({})
                setDraft({ id: uuidv7(), reason: '', entries: {} })
              }
            }}
          >
            Bỏ nháp
          </Button>
        )}
      </div>
    </section>
  )
}
