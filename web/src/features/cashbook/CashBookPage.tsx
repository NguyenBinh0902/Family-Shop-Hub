import { Plus } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useStore } from '@/features/stores/api'
import { formatMoney, todayInVietnam } from '@/lib/format/format'

import { useCashBook, type CashCategory, type CashEntry } from './api'
import { EntryForm } from './EntryForm'
import { cashMoved, categoryLabel, formatDay, signedAmount } from './labels'

/**
 * The cash book (UC-26, Q12): a range of days (this month by default) and
 * a category, the range's income and expense with adjustments counted,
 * entries newest first. Managers and owners only (cash.entry).
 */
export function CashBookPage() {
  const { storeId = '' } = useParams()
  const navigate = useNavigate()
  const store = useStore(storeId)
  const [params, setParams] = useSearchParams()
  const from = params.get('from') ?? undefined
  const to = params.get('to') ?? undefined
  const category = (params.get('category') ?? undefined) as CashCategory | undefined
  const pages = useCashBook(storeId, from, to, category)
  const [writing, setWriting] = useState(false)
  const book = pages.data?.pages[0]
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  const set = (k: string, v: string | undefined) => {
    const next = new URLSearchParams(params)
    if (v) next.set(k, v)
    else next.delete(k)
    setParams(next, { replace: true })
  }
  const writable = store.data?.status === 'ACTIVE'

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-xl font-semibold">Sổ thu chi</h1>
        {writable && (
          <Button
            className="h-11"
            onClick={() => {
              setWriting(true)
            }}
          >
            <Plus aria-hidden /> Ghi phiếu
          </Button>
        )}
      </div>
      <div className="grid grid-cols-2 gap-2">
        <Field
          label="Từ ngày"
          type="date"
          max={todayInVietnam()}
          value={from ?? book?.from ?? ''}
          error={fieldError(pages.error, 'from')}
          onChange={(e) => {
            set('from', e.target.value || undefined)
          }}
        />
        <Field
          label="Đến ngày"
          type="date"
          value={to ?? book?.to ?? ''}
          error={fieldError(pages.error, 'to')}
          onChange={(e) => {
            set('to', e.target.value || undefined)
          }}
        />
      </div>
      <SelectField
        label="Danh mục"
        value={category ?? ''}
        onChange={(e) => {
          set('category', e.target.value || undefined)
        }}
      >
        <option value="">Tất cả</option>
        {(Object.keys(categoryLabel) as CashCategory[]).map((c) => (
          <option key={c} value={c}>
            {categoryLabel[c]}
          </option>
        ))}
      </SelectField>
      <FormError message={formError(pages.error)} />
      {book && (
        <dl className="grid grid-cols-3 gap-2 rounded-xl border p-3 text-center">
          <div>
            <dt className="text-muted-foreground text-sm">Tổng thu</dt>
            <dd className="font-semibold text-green-700">{formatMoney(book.income)}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground text-sm">Tổng chi</dt>
            <dd className="text-destructive font-semibold">{formatMoney(book.expense)}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground text-sm">Còn lại</dt>
            <dd className="font-semibold">{formatMoney(book.income - book.expense)}</dd>
          </div>
        </dl>
      )}
      {pages.isSuccess && items.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">Không có phiếu nào.</p>
      )}
      {items.length > 0 && (
        <ul className="flex flex-col divide-y rounded-xl border">
          {items.map((e) => (
            <li key={e.id}>
              <EntryRow storeId={storeId} entry={e} />
            </li>
          ))}
        </ul>
      )}
      {pages.hasNextPage && (
        <Button
          variant="outline"
          className="h-11"
          disabled={pages.isFetchingNextPage}
          onClick={() => {
            void pages.fetchNextPage()
          }}
        >
          Xem thêm
        </Button>
      )}
      <Sheet open={writing} onOpenChange={setWriting}>
        <SheetContent side="bottom" className="max-h-dvh overflow-y-auto sm:mx-auto sm:max-w-lg">
          <SheetHeader>
            <SheetTitle>Ghi phiếu thu chi</SheetTitle>
          </SheetHeader>
          <div className="px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
            <EntryForm
              storeId={storeId}
              onDone={(e) => {
                setWriting(false)
                void navigate(`/stores/${storeId}/cashbook/${e.id}`)
              }}
            />
          </div>
        </SheetContent>
      </Sheet>
    </section>
  )
}

function EntryRow({ storeId, entry: e }: { storeId: string; entry: CashEntry }) {
  const moved = cashMoved(e)
  return (
    <Link
      to={`/stores/${storeId}/cashbook/${e.id}`}
      className="hover:bg-muted flex min-h-14 items-center justify-between gap-3 px-3 py-2"
    >
      <span className="flex min-w-0 flex-col">
        <span className="font-medium">
          {e.adjustsEntryId ? 'Điều chỉnh · ' : ''}
          {categoryLabel[e.category]}
        </span>
        <span className="text-muted-foreground truncate text-sm">
          {formatDay(e.occurredOn)}
          {e.note && ` · ${e.note}`}
        </span>
      </span>
      <span
        className={`shrink-0 font-semibold ${moved >= 0 ? 'text-green-700' : 'text-destructive'}`}
      >
        {signedAmount(moved)}
      </span>
    </Link>
  )
}
