import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { errorMessage } from '@/lib/api/client'

import { useEntities, useEntityActions, type BusinessEntity } from './api'
import { EntityForm } from './EntityForm'

/** UC-05: edit an entity, its bank accounts and wallets. */
export function EntityPage() {
  const { householdId = '', entityId = '' } = useParams()
  const entities = useEntities(householdId)
  const entity = entities.data?.find((e) => e.id === entityId)
  if (entities.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (!entity) return <p className="p-4">Không tìm thấy chủ thể kinh doanh.</p>
  return <Entity householdId={householdId} entity={entity} />
}

function Entity({ householdId, entity }: { householdId: string; entity: BusinessEntity }) {
  const navigate = useNavigate()
  const actions = useEntityActions(householdId, entity.id)
  const [saved, setSaved] = useState(false)
  const [account, setAccount] = useState({ bankName: '', accountNumber: '', accountHolder: '' })
  const [wallet, setWallet] = useState({ provider: '', account: '' })
  const failure = [
    actions.addAccount,
    actions.deactivateAccount,
    actions.addWallet,
    actions.deactivateWallet,
    actions.remove,
  ].find((m) => m.isError)?.error

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-6 p-4">
      <h1 className="text-xl font-semibold">{entity.legalName}</h1>
      {entity.missingTaxCode && (
        <p className="rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950">
          Bổ sung mã số thuế khi có.
        </p>
      )}
      <EntityForm
        initial={entity}
        submitLabel="Lưu thông tin"
        pending={actions.update.isPending}
        error={actions.update.error}
        onSubmit={(info) => {
          setSaved(false)
          actions.update.mutate(info, {
            onSuccess: () => {
              setSaved(true)
            },
          })
        }}
      />
      {saved && <p className="text-sm text-green-700">Đã lưu.</p>}
      <FormError message={failure ? errorMessage(failure) : undefined} />

      <section className="flex flex-col gap-3 border-t pt-4">
        <h2 className="font-semibold">Tài khoản ngân hàng</h2>
        {entity.bankAccounts.map((a) => (
          <Card key={a.id}>
            <CardContent className="flex items-center justify-between gap-2">
              <div className={a.active ? '' : 'text-muted-foreground'}>
                <p className="font-medium">{a.bankName}</p>
                <p className="text-sm">
                  {a.accountNumber} · {a.accountHolder}
                </p>
                {!a.active && <p className="text-xs">Đã ngưng dùng</p>}
              </div>
              {a.active && (
                <Button
                  variant="outline"
                  className="h-11"
                  onClick={() => {
                    if (
                      confirm(
                        'Ngưng dùng tài khoản này? Các thanh toán cũ vẫn giữ thông tin tài khoản.',
                      )
                    )
                      actions.deactivateAccount.mutate(a.id)
                  }}
                >
                  Ngưng dùng
                </Button>
              )}
            </CardContent>
          </Card>
        ))}
        <Field
          label="Ngân hàng"
          value={account.bankName}
          onChange={(e) => {
            setAccount({ ...account, bankName: e.target.value })
          }}
        />
        <Field
          label="Số tài khoản"
          inputMode="numeric"
          value={account.accountNumber}
          onChange={(e) => {
            setAccount({ ...account, accountNumber: e.target.value })
          }}
        />
        <Field
          label="Chủ tài khoản"
          value={account.accountHolder}
          onChange={(e) => {
            setAccount({ ...account, accountHolder: e.target.value })
          }}
        />
        <Button
          variant="outline"
          className="h-11"
          disabled={actions.addAccount.isPending}
          onClick={() => {
            actions.addAccount.mutate(account, {
              onSuccess: () => {
                setAccount({ bankName: '', accountNumber: '', accountHolder: '' })
              },
            })
          }}
        >
          Thêm tài khoản
        </Button>
      </section>

      <section className="flex flex-col gap-3 border-t pt-4">
        <h2 className="font-semibold">Ví điện tử</h2>
        {entity.wallets.map((w) => (
          <Card key={w.id}>
            <CardContent className="flex items-center justify-between gap-2">
              <div className={w.active ? '' : 'text-muted-foreground'}>
                <p className="font-medium">{w.provider}</p>
                <p className="text-sm">{w.account}</p>
                {!w.active && <p className="text-xs">Đã ngưng dùng</p>}
              </div>
              {w.active && (
                <Button
                  variant="outline"
                  className="h-11"
                  onClick={() => {
                    if (confirm('Ngưng dùng ví này?')) actions.deactivateWallet.mutate(w.id)
                  }}
                >
                  Ngưng dùng
                </Button>
              )}
            </CardContent>
          </Card>
        ))}
        <Field
          label="Ví (MoMo, ZaloPay...)"
          value={wallet.provider}
          onChange={(e) => {
            setWallet({ ...wallet, provider: e.target.value })
          }}
        />
        <Field
          label="Số tài khoản ví"
          value={wallet.account}
          onChange={(e) => {
            setWallet({ ...wallet, account: e.target.value })
          }}
        />
        <Button
          variant="outline"
          className="h-11"
          disabled={actions.addWallet.isPending}
          onClick={() => {
            actions.addWallet.mutate(wallet, {
              onSuccess: () => {
                setWallet({ provider: '', account: '' })
              },
            })
          }}
        >
          Thêm ví
        </Button>
      </section>

      <Button
        variant="ghost"
        className="text-destructive h-11"
        disabled={actions.remove.isPending}
        onClick={() => {
          if (confirm('Xóa chủ thể kinh doanh này? Chỉ xóa được khi không còn cửa hàng nào.'))
            actions.remove.mutate(undefined, {
              onSuccess: () => {
                void navigate(`/households/${householdId}/entities`, { replace: true })
              },
            })
        }}
      >
        Xóa chủ thể
      </Button>
    </section>
  )
}
