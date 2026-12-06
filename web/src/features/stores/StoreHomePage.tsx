import { Link, useParams } from 'react-router'

import { StoreDot } from '@/components/StoreDot'
import { Button } from '@/components/ui/button'
import { errorMessage } from '@/lib/api/client'
import { roleLabel } from '@/lib/roles'
import { StoreTypeIcon } from '@/components/StoreTypeIcon'
import { statusLabel } from '@/lib/stores'

import { useStore } from './api'

/** A store's home page. Sales and today's revenue arrive with M4. */
export function StoreHomePage() {
  const { storeId = '' } = useParams()
  const store = useStore(storeId)
  if (store.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (store.isError) return <p className="text-destructive p-4">{errorMessage(store.error)}</p>
  const s = store.data
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <div className="flex items-center gap-3">
        <StoreDot color={s.color} className="size-4" />
        <h1 className="text-xl font-semibold">{s.name}</h1>
      </div>
      <p className="text-muted-foreground flex items-center gap-2 text-sm">
        <StoreTypeIcon name={s.storeType.icon} className="size-4" />
        {s.storeType.name} · {roleLabel[s.role]}
      </p>
      {s.status !== 'ACTIVE' && (
        <p className="rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950">
          {statusLabel[s.status]}: cửa hàng chỉ xem được, không bán hay nhập hàng.
        </p>
      )}
      <p className="text-muted-foreground">
        Bán hàng, sản phẩm và kho sẽ có trong các bản cập nhật tới.
      </p>
      {s.role === 'OWNER' && (
        <Button asChild variant="outline" className="h-11 justify-start text-base">
          <Link to={`/stores/${s.id}/settings`}>Cài đặt cửa hàng</Link>
        </Button>
      )}
    </section>
  )
}
