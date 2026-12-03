import { Link } from 'react-router'

import { Card, CardContent } from '@/components/ui/card'
import { useMe } from '@/features/auth/session'
import { roleLabel } from '@/lib/roles'

/** Choosing a household when one belongs to several, or to none yet. */
export function HouseholdsPage() {
  const me = useMe().data
  if (!me) return null
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Chọn hộ</h1>
      {me.households.length === 0 && (
        <p className="text-muted-foreground">Bạn chưa thuộc hộ nào. Hãy nhờ Chủ hộ gửi link mời.</p>
      )}
      {me.households.map((h) => (
        <Link
          key={h.id}
          to={`/households/${h.id}/overview`}
          className="rounded-xl focus-visible:outline-2"
        >
          <Card className="min-h-11">
            <CardContent className="flex flex-col gap-1">
              <span className="font-medium">{h.name}</span>
              <span className="text-muted-foreground text-sm">
                {[...new Set(h.memberships.map((m) => roleLabel[m.role]))].join(', ')}
                {h.suspended ? ' · Đang tạm ngưng' : ''}
              </span>
            </CardContent>
          </Card>
        </Link>
      ))}
    </section>
  )
}
