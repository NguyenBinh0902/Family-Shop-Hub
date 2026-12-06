import { Link, useParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { useMe } from '@/features/auth/session'
import { errorMessage } from '@/lib/api/client'
import { formatDate } from '@/lib/format/format'
import { roleLabel } from '@/lib/roles'

import {
  useInvitations,
  useMembers,
  useRemoveMember,
  useRevokeInvitation,
  useRevokeMembership,
} from './members'

/** UC-04: members as cards, one per person, with their roles. */
export function MembersPage() {
  const { householdId = '' } = useParams()
  const me = useMe().data
  const members = useMembers(householdId)
  const invitations = useInvitations(householdId)
  const revoke = useRevokeMembership(householdId)
  const remove = useRemoveMember(householdId)
  const revokeInvitation = useRevokeInvitation(householdId)
  const failure = [revoke, remove, revokeInvitation].find((m) => m.isError)?.error
  const stores = me?.households.find((h) => h.id === householdId)?.stores ?? []
  const storeName = (id: string) => stores.find((s) => s.id === id)?.name ?? 'cửa hàng'

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Thành viên</h1>
      <FormError
        message={
          failure
            ? errorMessage(failure)
            : members.isError
              ? errorMessage(members.error)
              : undefined
        }
      />
      {members.isPending && <p className="text-muted-foreground">Đang tải…</p>}

      {members.data?.map((m) => (
        <Card key={m.userId}>
          <CardContent className="flex flex-col gap-2">
            <div>
              <p className="font-medium">
                {m.displayName}
                {m.userId === me?.user.id ? ' (bạn)' : ''}
              </p>
              <p className="text-muted-foreground text-sm">{m.phone}</p>
            </div>
            <ul className="flex flex-col gap-1">
              {m.roles.map((r) => (
                <li key={r.id} className="flex min-h-11 items-center justify-between gap-2">
                  <span>
                    {roleLabel[r.role]}
                    {r.storeId ? ` · ${storeName(r.storeId)}` : ''}
                  </span>
                  {m.roles.length > 1 && (
                    <Button
                      variant="outline"
                      className="h-11"
                      disabled={revoke.isPending}
                      onClick={() => {
                        if (confirm(`Thu hồi vai trò ${roleLabel[r.role]} của ${m.displayName}?`))
                          revoke.mutate(r.id)
                      }}
                    >
                      Thu hồi
                    </Button>
                  )}
                </li>
              ))}
            </ul>
            <Button
              variant="outline"
              className="text-destructive h-11"
              disabled={remove.isPending}
              onClick={() => {
                const who = m.userId === me?.user.id ? 'chính bạn' : m.displayName
                if (confirm(`Xóa ${who} khỏi hộ? Người này sẽ mất mọi quyền ngay lập tức.`))
                  remove.mutate(m.userId)
              }}
            >
              Xóa khỏi hộ
            </Button>
          </CardContent>
        </Card>
      ))}

      {invitations.data && invitations.data.length > 0 && (
        <>
          <h2 className="mt-2 font-semibold">Lời mời đang chờ</h2>
          {invitations.data.map((i) => (
            <Card key={i.id}>
              <CardContent className="flex items-center justify-between gap-2">
                <div>
                  <p>
                    {roleLabel[i.role]}
                    {i.storeId ? ` · ${storeName(i.storeId)}` : ''}
                  </p>
                  <p className="text-muted-foreground text-sm">Hết hạn {formatDate(i.expiresAt)}</p>
                </div>
                <Button
                  variant="outline"
                  className="h-11"
                  disabled={revokeInvitation.isPending}
                  onClick={() => {
                    if (confirm('Thu hồi lời mời này? Link đã gửi sẽ không dùng được nữa.'))
                      revokeInvitation.mutate(i.id)
                  }}
                >
                  Thu hồi
                </Button>
              </CardContent>
            </Card>
          ))}
        </>
      )}

      <Button asChild className="mt-2 h-11 text-base">
        <Link to={`/households/${householdId}/members/invite`}>Mời thành viên</Link>
      </Button>
    </section>
  )
}
