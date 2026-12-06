import { Link, useParams } from 'react-router'

import { StoreDot } from '@/components/StoreDot'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { isOwnerOf, useMe } from '@/features/auth/session'
import { roleLabel } from '@/lib/roles'
import { lastStore, statusLabel } from '@/lib/stores'

/** "Toàn hộ" (UC-07): the household's stores. Reports come with M8. */
export function OverviewPage() {
  const { householdId = '' } = useParams()
  const me = useMe().data
  const household = me?.households.find((h) => h.id === householdId)
  if (!me || !household) return <p className="p-4">Bạn không thuộc hộ này.</p>
  const owner = isOwnerOf(me, householdId)

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">{household.name}</h1>
      {household.suspended && (
        <p className="text-destructive">Hộ đang tạm ngưng, chỉ xem được dữ liệu.</p>
      )}
      <h2 className="font-semibold">Cửa hàng</h2>
      {household.stores.length === 0 && (
        <p className="text-muted-foreground">Chưa có cửa hàng nào.</p>
      )}
      {household.stores.map((s) => (
        <Link
          key={s.id}
          to={`/stores/${s.id}`}
          className="rounded-xl focus-visible:outline-2"
          onClick={() => {
            lastStore.set(me.user.id, s.id)
          }}
        >
          <Card>
            <CardContent className="flex items-center gap-3">
              <StoreDot color={s.color} />
              <span className="flex min-w-0 flex-col">
                <span className="truncate font-medium">{s.name}</span>
                <span className="text-muted-foreground text-sm">
                  {s.status === 'ACTIVE' ? roleLabel[s.role] : statusLabel[s.status]}
                </span>
              </span>
            </CardContent>
          </Card>
        </Link>
      ))}
      {owner && (
        <>
          <Button asChild className="h-11 text-base">
            <Link to={`/households/${householdId}/stores/new`}>Thêm cửa hàng</Link>
          </Button>
          <Button asChild variant="outline" className="h-11 justify-start text-base">
            <Link to={`/households/${householdId}/members`}>Thành viên</Link>
          </Button>
          <Button asChild variant="outline" className="h-11 justify-start text-base">
            <Link to={`/households/${householdId}/entities`}>Chủ thể kinh doanh</Link>
          </Button>
        </>
      )}
    </section>
  )
}
