import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { lastStore } from '@/lib/stores'
import { api, ApiError, errorMessage, unwrap } from '@/lib/api/client'
import { formatDate } from '@/lib/format/format'
import { roleLabel } from '@/lib/roles'

import { AuthCard } from './AuthCard'
import { isOwnerOf, meKey, pendingInvitation, useMe, type Me } from './session'

/** Takes the code from the link (#code), then hides it from the address bar. */
function useInvitationCode(): string | null {
  const [code] = useState(() => {
    const fromLink = window.location.hash.slice(1)
    if (fromLink) pendingInvitation.set(fromLink)
    return fromLink || pendingInvitation.get()
  })
  useEffect(() => {
    if (window.location.hash) history.replaceState(null, '', window.location.pathname)
  }, [])
  return code
}

/** UC-03 from the invitee's side. */
export function InvitePage() {
  const code = useInvitationCode()
  const me = useMe()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const preview = useQuery({
    queryKey: ['invitation', code],
    enabled: code !== null,
    retry: false,
    queryFn: async () =>
      unwrap(await api.POST('/invitations/lookup', { body: { code: code ?? '' } })),
  })
  const accept = useMutation({
    mutationFn: async () =>
      unwrap(await api.POST('/invitations/accept', { body: { code: code ?? '' } })),
    onSuccess: async (joined) => {
      pendingInvitation.clear()
      await queryClient.invalidateQueries({ queryKey: meKey })
      const fresh = queryClient.getQueryData<Me | null>(meKey)
      void navigate(joinedPath(fresh, joined.householdId, preview.data?.storeName), {
        replace: true,
      })
    },
  })

  if (!code) {
    return (
      <AuthCard title="Lời mời">
        <p>Link mời không hợp lệ. Bạn hãy xin Chủ hộ gửi lại link.</p>
      </AuthCard>
    )
  }
  if (preview.isPending) return <AuthCard title="Lời mời">Đang tải lời mời…</AuthCard>
  if (preview.isError) {
    if (preview.error instanceof ApiError && preview.error.status !== 500) pendingInvitation.clear()
    return (
      <AuthCard title="Lời mời">
        <FormError message={errorMessage(preview.error)} />
      </AuthCard>
    )
  }

  const p = preview.data
  return (
    <AuthCard title="Bạn được mời tham gia">
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
        <dt className="text-muted-foreground">Hộ</dt>
        <dd className="font-medium">{p.householdName}</dd>
        <dt className="text-muted-foreground">Vai trò</dt>
        <dd>
          {roleLabel[p.role]}
          {p.storeName ? ` · ${p.storeName}` : ''}
        </dd>
        <dt className="text-muted-foreground">Hạn dùng</dt>
        <dd>{formatDate(p.expiresAt)}</dd>
      </dl>
      {me.data ? (
        <>
          <FormError message={accept.isError ? errorMessage(accept.error) : undefined} />
          <Button
            className="h-11 text-base"
            disabled={accept.isPending}
            onClick={() => {
              accept.mutate()
            }}
          >
            Tham gia
          </Button>
        </>
      ) : (
        <>
          <Button asChild className="h-11 text-base">
            <Link to="/register">Tạo tài khoản và tham gia</Link>
          </Button>
          <Button asChild variant="outline" className="h-11 text-base">
            <Link to="/login?next=%2Finvite">Tôi đã có tài khoản</Link>
          </Button>
        </>
      )}
    </AuthCard>
  )
}

/**
 * Managers and staff land in the store they were invited to; owners on the
 * household. The store is found by the name the invitation showed, since
 * accepting returns only the household; names may repeat (setup Q7), so a
 * doubtful match falls back to the household.
 */
function joinedPath(
  me: Me | null | undefined,
  householdId: string,
  storeName: string | undefined,
): string {
  const household = me?.households.find((h) => h.id === householdId)
  const matches = household?.stores.filter((s) => s.name === storeName) ?? []
  if (me && storeName && matches.length === 1) {
    lastStore.set(me.user.id, matches[0].id)
    return `/stores/${matches[0].id}`
  }
  return me && isOwnerOf(me, householdId) ? `/households/${householdId}/overview` : '/households'
}
