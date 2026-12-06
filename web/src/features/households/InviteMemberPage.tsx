import { useState } from 'react'
import { Link, useParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ChoiceCard } from '@/components/form/ChoiceCard'
import { StoreDot } from '@/components/StoreDot'
import { useMe } from '@/features/auth/session'
import { errorMessage } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'
import { roleLabel } from '@/lib/roles'

import { useCreateInvitation } from './members'

const roleHint: Record<components['schemas']['Role'], string> = {
  STAFF: 'Bán hàng, nhập kho, thu nợ ở một cửa hàng',
  MANAGER: 'Mọi việc ở một cửa hàng, xem báo cáo cửa hàng đó',
  OWNER: 'Toàn quyền ở mọi cửa hàng của hộ, như bạn',
}

type Role = components['schemas']['Role']

/**
 * UC-03: the owner picks a role, and a store for managers and staff, then
 * sends the link themselves (Zalo, SMS).
 */
export function InviteMemberPage() {
  const { householdId = '' } = useParams()
  const me = useMe().data
  const create = useCreateInvitation(householdId)
  const [role, setRole] = useState<Role>('STAFF')
  const [storeId, setStoreId] = useState('')
  const [copied, setCopied] = useState(false)
  const link = create.data ? `${window.location.origin}/invite#${create.data.code}` : null
  const canShare = typeof navigator.share === 'function'
  // Closed stores take no new people (UC-03).
  const stores =
    me?.households.find((h) => h.id === householdId)?.stores.filter((s) => s.status !== 'CLOSED') ??
    []
  const needsStore = role !== 'OWNER'
  const chosenStore = storeId || (stores.length === 1 ? stores[0].id : '')

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">Mời thành viên</h1>
      {!link ? (
        <>
          <div role="radiogroup" aria-label="Vai trò" className="flex flex-col gap-2">
            {(['STAFF', 'MANAGER', 'OWNER'] as const).map((r) => (
              <ChoiceCard
                key={r}
                label={roleLabel[r]}
                selected={role === r}
                onSelect={() => {
                  setRole(r)
                }}
              >
                <span className="flex flex-col">
                  <span className="font-medium">{roleLabel[r]}</span>
                  <span className="text-muted-foreground text-sm">{roleHint[r]}</span>
                </span>
              </ChoiceCard>
            ))}
          </div>
          {needsStore && (
            <fieldset className="flex flex-col gap-2">
              <legend className="mb-1.5 text-sm font-medium">Ở cửa hàng</legend>
              {stores.length === 0 && (
                <p className="text-muted-foreground text-sm">Hãy tạo cửa hàng trước.</p>
              )}
              {stores.map((s) => (
                <ChoiceCard
                  key={s.id}
                  label={s.name}
                  selected={chosenStore === s.id}
                  onSelect={() => {
                    setStoreId(s.id)
                  }}
                >
                  <StoreDot color={s.color} className="mt-1 size-3" />
                  <span>{s.name}</span>
                </ChoiceCard>
              ))}
            </fieldset>
          )}
          <FormError message={create.isError ? errorMessage(create.error) : undefined} />
          <Button
            className="h-11 text-base"
            disabled={create.isPending || (needsStore && !chosenStore)}
            onClick={() => {
              create.mutate(needsStore ? { role, storeId: chosenStore } : { role })
            }}
          >
            Tạo link mời
          </Button>
        </>
      ) : (
        <>
          <p>Gửi link này cho người được mời. Link dùng được một lần trong 7 ngày.</p>
          <Input
            readOnly
            value={link}
            aria-label="Link mời"
            className="h-11"
            onFocus={(e) => {
              e.target.select()
            }}
          />
          <Button
            className="h-11 text-base"
            onClick={() => {
              void navigator.clipboard.writeText(link).then(() => {
                setCopied(true)
              })
            }}
          >
            {copied ? 'Đã sao chép' : 'Sao chép link'}
          </Button>
          {canShare && (
            <Button
              variant="outline"
              className="h-11 text-base"
              onClick={() => {
                navigator
                  .share({ title: 'Lời mời FamilyShop Hub', url: link })
                  .catch(() => undefined)
              }}
            >
              Chia sẻ
            </Button>
          )}
        </>
      )}
      <Link className="text-primary py-2 underline" to={`/households/${householdId}/members`}>
        Quay lại danh sách thành viên
      </Link>
    </section>
  )
}
