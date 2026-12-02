import { Link, useParams } from 'react-router'

import { Button } from '@/components/ui/button'
import { isOwnerOf, useMe } from '@/features/auth/session'

/** Temporary household page: reports come with M8, stores with M2. */
export function OverviewPage() {
  const { householdId = '' } = useParams()
  const me = useMe().data
  const household = me?.households.find((h) => h.id === householdId)
  if (!me || !household) return <p className="p-4">Bạn không thuộc hộ này.</p>

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">{household.name}</h1>
      {household.suspended && (
        <p className="text-destructive">Hộ đang tạm ngưng, chỉ xem được dữ liệu.</p>
      )}
      <p className="text-muted-foreground">Cửa hàng và báo cáo sẽ có trong các bản cập nhật tới.</p>
      {isOwnerOf(me, householdId) && (
        <Button asChild variant="outline" className="h-11 justify-start text-base">
          <Link to={`/households/${householdId}/members`}>Thành viên</Link>
        </Button>
      )}
      {me.households.length > 1 && (
        <Link className="text-primary py-2 underline" to="/households">
          Đổi hộ khác
        </Link>
      )}
    </section>
  )
}
