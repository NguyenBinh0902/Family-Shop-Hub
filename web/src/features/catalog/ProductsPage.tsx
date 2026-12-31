import { Plus, Search } from 'lucide-react'
import { useDeferredValue, useState } from 'react'
import { Link, useParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { can } from '@/lib/permissions'

import { useCategories, useProducts, type ProductFilter } from './api'

/** Which group the chips filter on: every product, no group, or one group. */
type Group = { kind: 'all' } | { kind: 'none' } | { kind: 'one'; id: string }

/** UC-09: the store's products, searchable without accents, by group and status. */
export function ProductsPage() {
  const { storeId = '' } = useParams()
  const store = useStore(storeId).data
  const categories = useCategories(storeId)
  const [q, setQ] = useState('')
  const [group, setGroup] = useState<Group>({ kind: 'all' })
  const [discontinued, setDiscontinued] = useState(false)
  // Typing stays smooth: the list follows the box a moment later.
  const search = useDeferredValue(q.trim())

  const query: ProductFilter = { status: discontinued ? 'DISCONTINUED' : 'ACTIVE' }
  if (search) query.q = search
  if (group.kind === 'none') query.uncategorised = true
  if (group.kind === 'one') query.categoryId = group.id
  const products = useProducts(storeId, query)
  const manage = store ? can(store.role, 'catalog.manage') : false
  const categoryName = new Map(categories.data?.map((c) => [c.id, c.name]))

  const chip = (selected: boolean) =>
    `h-11 shrink-0 rounded-full border px-4 text-sm ${selected ? 'bg-primary text-primary-foreground border-primary' : 'hover:bg-muted'}`

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-xl font-semibold">Sản phẩm</h1>
        {manage && (
          <div className="flex gap-2">
            {store?.capabilities.includes('fnb.options') && (
              <Button asChild variant="outline" className="h-11">
                <Link to={`/stores/${storeId}/option-groups`}>Tùy chọn</Link>
              </Button>
            )}
            <Button asChild variant="outline" className="h-11">
              <Link to={`/stores/${storeId}/categories`}>Nhóm</Link>
            </Button>
          </div>
        )}
      </div>
      <div className="relative">
        <Search className="text-muted-foreground absolute top-3.5 left-3 size-4" aria-hidden />
        <Input
          type="search"
          aria-label="Tìm sản phẩm"
          placeholder="Tìm theo tên hoặc mã"
          className="h-11 pl-9 text-base"
          value={q}
          onChange={(e) => {
            setQ(e.target.value)
          }}
        />
      </div>
      <div
        className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-1"
        role="group"
        aria-label="Lọc theo nhóm"
      >
        <button
          type="button"
          aria-pressed={group.kind === 'all'}
          className={chip(group.kind === 'all')}
          onClick={() => {
            setGroup({ kind: 'all' })
          }}
        >
          Tất cả
        </button>
        {categories.data?.map((c) => (
          <button
            key={c.id}
            type="button"
            aria-pressed={group.kind === 'one' && group.id === c.id}
            className={chip(group.kind === 'one' && group.id === c.id)}
            onClick={() => {
              setGroup({ kind: 'one', id: c.id })
            }}
          >
            {c.name}
          </button>
        ))}
        <button
          type="button"
          aria-pressed={group.kind === 'none'}
          className={chip(group.kind === 'none')}
          onClick={() => {
            setGroup({ kind: 'none' })
          }}
        >
          Chưa phân nhóm
        </button>
      </div>
      <div
        className="bg-muted grid grid-cols-2 rounded-lg p-1"
        role="group"
        aria-label="Trạng thái"
      >
        {[false, true].map((d) => (
          <button
            key={String(d)}
            type="button"
            aria-pressed={discontinued === d}
            className={`h-9 rounded-md text-sm ${discontinued === d ? 'bg-background font-medium shadow-sm' : ''}`}
            onClick={() => {
              setDiscontinued(d)
            }}
          >
            {d ? 'Ngừng bán' : 'Đang bán'}
          </button>
        ))}
      </div>
      <FormError message={products.isError ? errorMessage(products.error) : undefined} />
      {products.data?.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">
          {search ? 'Không tìm thấy sản phẩm nào.' : 'Chưa có sản phẩm nào.'}
        </p>
      )}
      <ul className="flex flex-col divide-y rounded-xl border">
        {products.data?.map((p) => {
          const row = (
            <>
              <span className="flex min-w-0 flex-col">
                <span className="truncate font-medium">{p.name}</span>
                <span className="text-muted-foreground truncate text-sm">
                  {(p.categoryId && categoryName.get(p.categoryId)) ?? 'Chưa phân nhóm'}
                  {!p.isSellable && ' · Nguyên liệu'}
                </span>
              </span>
              <span className="shrink-0 text-right text-sm">
                {formatMoney(p.sellPrice)}
                <span className="text-muted-foreground block">/{p.unit}</span>
              </span>
            </>
          )
          return (
            <li key={p.id}>
              {manage ? (
                <Link
                  to={`/stores/${storeId}/products/${p.id}`}
                  className="hover:bg-muted flex min-h-14 items-center justify-between gap-3 px-3 py-2"
                >
                  {row}
                </Link>
              ) : (
                <div className="flex min-h-14 items-center justify-between gap-3 px-3 py-2">
                  {row}
                </div>
              )}
            </li>
          )
        })}
      </ul>
      {manage && (
        <Button asChild className="h-11 text-base">
          <Link to={`/stores/${storeId}/products/new`}>
            <Plus aria-hidden /> Thêm sản phẩm
          </Link>
        </Button>
      )}
    </section>
  )
}
