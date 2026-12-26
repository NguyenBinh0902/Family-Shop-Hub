import { Plus, Search } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { useDebounced } from '@/lib/useDebounced'

import { useCreateCustomer, useCustomers } from './api'
import { CustomerForm } from './CustomerForm'

/**
 * The household's customers (UC-22) with their debt at this store;
 * ?owing=1 keeps those who owe here (the home card, M5 Q5).
 */
export function CustomersPage() {
  const { storeId = '' } = useParams()
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const owing = params.get('owing') === '1'
  const [q, setQ] = useState('')
  const [adding, setAdding] = useState(false)
  const search = useDebounced(q.trim())
  const pages = useCustomers(storeId, search, owing)
  const create = useCreateCustomer(storeId)
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-xl font-semibold">Khách hàng</h1>
        <Button
          className="h-11"
          onClick={() => {
            setAdding(true)
          }}
        >
          <Plus aria-hidden /> Thêm khách
        </Button>
      </div>
      <div className="relative">
        <Search className="text-muted-foreground absolute top-3.5 left-3 size-4" aria-hidden />
        <Input
          type="search"
          aria-label="Tìm khách"
          placeholder="Số điện thoại hoặc tên"
          className="h-11 pl-9 text-base"
          value={q}
          onChange={(e) => {
            setQ(e.target.value)
          }}
        />
      </div>
      <div className="grid grid-cols-2 gap-1" role="radiogroup" aria-label="Lọc">
        {[false, true].map((o) => (
          <button
            key={String(o)}
            type="button"
            role="radio"
            aria-checked={owing === o}
            className={`h-11 rounded-lg border text-sm ${owing === o ? 'border-primary ring-primary ring-2' : ''}`}
            onClick={() => {
              setParams(o ? { owing: '1' } : {}, { replace: true })
            }}
          >
            {o ? 'Đang nợ' : 'Tất cả'}
          </button>
        ))}
      </div>
      <FormError message={pages.isError ? errorMessage(pages.error) : undefined} />
      {pages.isSuccess && items.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">
          {search
            ? 'Không tìm thấy khách nào.'
            : owing
              ? 'Không khách nào đang nợ.'
              : 'Chưa có khách nào.'}
        </p>
      )}
      {items.length > 0 && (
        <ul className="flex flex-col divide-y rounded-xl border">
          {items.map((c) => (
            <li key={c.id}>
              <Link
                to={`/stores/${storeId}/customers/${c.id}`}
                className="hover:bg-muted flex min-h-14 items-center justify-between gap-3 px-3 py-2"
              >
                <span className="flex min-w-0 flex-col">
                  <span className="font-medium">{c.name}</span>
                  <span className="text-muted-foreground text-sm">{c.phone ?? 'Không có SĐT'}</span>
                </span>
                {c.debt > 0 && (
                  <span className="text-destructive font-semibold">{formatMoney(c.debt)}</span>
                )}
              </Link>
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
      <Sheet
        open={adding}
        onOpenChange={(open) => {
          setAdding(open)
          create.reset()
        }}
      >
        <SheetContent side="bottom">
          <SheetHeader>
            <SheetTitle>Thêm khách</SheetTitle>
          </SheetHeader>
          <div className="px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
            <CustomerForm
              submitLabel="Lưu khách"
              pending={create.isPending}
              error={create.error}
              onSubmit={(body) => {
                // A phone already known opens that customer (BR-20).
                create.mutate(body, {
                  onSuccess: (r) => {
                    void navigate(`/stores/${storeId}/customers/${r.customer.id}`)
                  },
                })
              }}
            />
          </div>
        </SheetContent>
      </Sheet>
    </section>
  )
}
