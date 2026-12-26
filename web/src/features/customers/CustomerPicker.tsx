import { Plus, Search } from 'lucide-react'
import { useState } from 'react'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { useDebounced } from '@/lib/useDebounced'

import { useCreateCustomer, useCustomers } from './api'
import { CustomerForm } from './CustomerForm'

export type PickedCustomer = { id: string; name: string; phone?: string; debt?: number }

/**
 * Find a customer of the household by phone or name, or add one, in a
 * sheet (UC-22, M5 Q6). Each hit shows the debt at this store only (BR-21).
 */
export function CustomerPicker(props: {
  storeId: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onPick: (c: PickedCustomer) => void
}) {
  const [q, setQ] = useState('')
  const [adding, setAdding] = useState(false)
  const search = useDebounced(q.trim())
  const hits = useCustomers(props.storeId, search)
  const create = useCreateCustomer(props.storeId)
  const items = hits.data?.pages.flatMap((p) => p.items) ?? []
  // A typed number starts the new customer's phone; a typed name, the name.
  const typedPhone = /^[\d\s+]+$/.test(q.trim())

  function pick(c: PickedCustomer) {
    props.onPick(c)
    props.onOpenChange(false)
    setQ('')
    setAdding(false)
    create.reset()
  }

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent side="bottom" className="h-[85dvh] max-h-[85dvh] sm:mx-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{adding ? 'Thêm khách' : 'Chọn khách'}</SheetTitle>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-3 overflow-y-auto px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          {adding ? (
            <CustomerForm
              initial={typedPhone ? { name: '', phone: q.trim() } : { name: q.trim() }}
              submitLabel="Lưu và chọn"
              pending={create.isPending}
              error={create.error}
              onCancel={() => {
                setAdding(false)
                create.reset()
              }}
              onSubmit={(body) => {
                // A phone already known gives that customer back (BR-20).
                create.mutate(body, {
                  onSuccess: (r) => {
                    pick(r.customer)
                  },
                })
              }}
            />
          ) : (
            <>
              <div className="relative">
                <Search
                  className="text-muted-foreground absolute top-3.5 left-3 size-4"
                  aria-hidden
                />
                <Input
                  type="search"
                  aria-label="Tìm khách"
                  placeholder="Số điện thoại hoặc tên"
                  className="h-11 pl-9 text-base"
                  autoFocus
                  value={q}
                  onChange={(e) => {
                    setQ(e.target.value)
                  }}
                />
              </div>
              <Button
                variant="outline"
                className="h-11 justify-start"
                onClick={() => {
                  setAdding(true)
                }}
              >
                <Plus aria-hidden /> Thêm khách mới
              </Button>
              <FormError message={hits.isError ? errorMessage(hits.error) : undefined} />
              <ul className="flex flex-col divide-y rounded-xl border empty:hidden">
                {items.map((c) => (
                  <li key={c.id}>
                    <button
                      type="button"
                      className="hover:bg-muted flex min-h-14 w-full items-center justify-between gap-3 px-3 py-2 text-left"
                      onClick={() => {
                        pick(c)
                      }}
                    >
                      <span className="flex min-w-0 flex-col">
                        <span className="font-medium">{c.name}</span>
                        <span className="text-muted-foreground text-sm">
                          {c.phone ?? 'Không có SĐT'}
                        </span>
                      </span>
                      {c.debt > 0 && (
                        <span className="text-destructive text-sm font-medium">
                          Nợ {formatMoney(c.debt)}
                        </span>
                      )}
                    </button>
                  </li>
                ))}
              </ul>
              {hits.isSuccess && items.length === 0 && (
                <p className="text-muted-foreground text-center text-sm">
                  {search ? 'Không tìm thấy khách nào.' : 'Chưa có khách nào.'}
                </p>
              )}
              {hits.hasNextPage && (
                <Button
                  variant="outline"
                  className="h-11"
                  disabled={hits.isFetchingNextPage}
                  onClick={() => {
                    void hits.fetchNextPage()
                  }}
                >
                  Xem thêm
                </Button>
              )}
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
