import { useState } from 'react'
import { Link, useParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { errorMessage } from '@/lib/api/client'

import { useCreateInvitation } from './members'

/**
 * UC-03: creates a link the owner sends themselves (Zalo, SMS). Managers and
 * staff are invited per store, which comes with M2; until then only owners.
 */
export function InviteMemberPage() {
  const { householdId = '' } = useParams()
  const create = useCreateInvitation(householdId)
  const [copied, setCopied] = useState(false)
  const link = create.data ? `${window.location.origin}/invite#${create.data.code}` : null
  const canShare = typeof navigator.share === 'function'

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">Mời thành viên</h1>
      {!link ? (
        <>
          <p>
            Người được mời sẽ là <strong>Chủ hộ</strong>, có toàn quyền như bạn. Mời Quản lý hoặc
            Nhân viên theo từng cửa hàng sẽ có khi bạn tạo cửa hàng.
          </p>
          <FormError message={create.isError ? errorMessage(create.error) : undefined} />
          <Button
            className="h-11 text-base"
            disabled={create.isPending}
            onClick={() => {
              create.mutate()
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
