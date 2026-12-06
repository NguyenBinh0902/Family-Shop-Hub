import { useState } from 'react'
import { useParams } from 'react-router'

import { ColorPicker } from '@/components/form/ColorPicker'
import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { useEntities } from '@/features/entities/api'
import { ApiError, errorMessage } from '@/lib/api/client'
import { statusLabel } from '@/lib/stores'

import { useStore, useStoreStatus, useUpdateStore, type Store } from './api'

/** UC-08: edit, suspend or resume, and close a store. Owners only. */
export function StoreSettingsPage() {
  const { storeId = '' } = useParams()
  const store = useStore(storeId)
  if (store.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (store.isError) return <p className="text-destructive p-4">{errorMessage(store.error)}</p>
  // Keyed by the version of the data so the form restarts from fresh values.
  return <Settings key={`${store.data.id}-${store.data.status}`} store={store.data} />
}

function Settings({ store }: { store: Store }) {
  const update = useUpdateStore(store.id)
  const status = useStoreStatus(store.id)
  const entities = useEntities(store.householdId)
  const [form, setForm] = useState({
    name: store.name,
    address: store.address,
    phone: store.phone ?? '',
    color: store.color,
    businessEntityId: store.businessEntityId,
    allowNegativeStock: store.allowNegativeStock,
    staffDiscountCapPercent: String(store.staffDiscountCapPercent),
  })
  const [saved, setSaved] = useState(false)
  const [confirmName, setConfirmName] = useState('')
  const readOnly = store.status !== 'ACTIVE'
  const fieldError = (field: string) =>
    update.error instanceof ApiError
      ? update.error.problem?.errors?.find((e) => e.field === field)?.message
      : undefined

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-6 p-4">
      <h1 className="text-xl font-semibold">Cài đặt cửa hàng</h1>

      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          setSaved(false)
          update.mutate(
            {
              name: form.name,
              address: form.address,
              phone: form.phone,
              color: form.color,
              businessEntityId: form.businessEntityId,
              allowNegativeStock: form.allowNegativeStock,
              staffDiscountCapPercent: Number(form.staffDiscountCapPercent),
            },
            {
              onSuccess: () => {
                setSaved(true)
              },
            },
          )
        }}
      >
        {readOnly && (
          <p className="rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950">
            Cửa hàng {statusLabel[store.status].toLowerCase()}, chỉ xem được.
          </p>
        )}
        <fieldset disabled={readOnly} className="flex flex-col gap-4">
          <Field
            label="Tên cửa hàng"
            value={form.name}
            error={fieldError('name')}
            onChange={(e) => {
              setForm({ ...form, name: e.target.value })
            }}
          />
          <Field
            label="Địa chỉ"
            value={form.address}
            error={fieldError('address')}
            onChange={(e) => {
              setForm({ ...form, address: e.target.value })
            }}
          />
          <Field
            label="Số điện thoại cửa hàng"
            type="tel"
            value={form.phone}
            error={fieldError('phone')}
            onChange={(e) => {
              setForm({ ...form, phone: e.target.value })
            }}
          />
          <ColorPicker
            value={form.color}
            onChange={(color) => {
              setForm({ ...form, color })
            }}
          />
          <label className="flex min-h-11 flex-col gap-1.5 text-sm font-medium">
            Chủ thể kinh doanh
            <select
              className="h-11 rounded-md border px-2 text-base font-normal"
              value={form.businessEntityId}
              disabled={store.hasTransactions}
              onChange={(e) => {
                setForm({ ...form, businessEntityId: e.target.value })
              }}
            >
              {(entities.data ?? []).map((e) => (
                <option key={e.id} value={e.id}>
                  {e.legalName}
                </option>
              ))}
            </select>
            {store.hasTransactions && (
              <span className="text-muted-foreground font-normal">
                Cửa hàng đã có giao dịch nên không đổi được.
              </span>
            )}
          </label>
          <label className="flex min-h-11 items-center gap-3 text-sm">
            <input
              type="checkbox"
              className="size-5"
              checked={form.allowNegativeStock}
              onChange={(e) => {
                setForm({ ...form, allowNegativeStock: e.target.checked })
              }}
            />
            Cho bán khi trong kho không đủ hàng
          </label>
          <Field
            label="Nhân viên được giảm giá tối đa (%)"
            type="number"
            inputMode="numeric"
            min={0}
            max={100}
            value={form.staffDiscountCapPercent}
            error={fieldError('staffDiscountCapPercent')}
            onChange={(e) => {
              setForm({ ...form, staffDiscountCapPercent: e.target.value })
            }}
          />
          <FormError
            message={update.isError && !fieldError('name') ? errorMessage(update.error) : undefined}
          />
          {saved && <p className="text-sm text-green-700">Đã lưu.</p>}
          <Button type="submit" className="h-11 text-base" disabled={update.isPending}>
            Lưu
          </Button>
        </fieldset>
      </form>

      {store.status !== 'CLOSED' && (
        <section className="flex flex-col gap-3 border-t pt-4">
          <h2 className="font-semibold">Tạm ngưng</h2>
          <p className="text-muted-foreground text-sm">
            Cửa hàng tạm ngưng chỉ xem được, mở lại lúc nào cũng được.
          </p>
          <FormError
            message={
              status.suspend.isError
                ? errorMessage(status.suspend.error)
                : status.resume.isError
                  ? errorMessage(status.resume.error)
                  : undefined
            }
          />
          {store.status === 'ACTIVE' ? (
            <Button
              variant="outline"
              className="h-11"
              disabled={status.suspend.isPending}
              onClick={() => {
                status.suspend.mutate()
              }}
            >
              Tạm ngưng cửa hàng
            </Button>
          ) : (
            <Button
              className="h-11"
              disabled={status.resume.isPending}
              onClick={() => {
                status.resume.mutate()
              }}
            >
              Mở lại cửa hàng
            </Button>
          )}
        </section>
      )}

      {store.status !== 'CLOSED' && (
        <section className="border-destructive/40 flex flex-col gap-3 rounded-xl border p-3">
          <h2 className="text-destructive font-semibold">Đóng cửa hàng</h2>
          <p className="text-sm">
            Đóng là vĩnh viễn: không mở lại được, dữ liệu vẫn giữ để xem. Gõ lại tên{' '}
            <strong>{store.name}</strong> để xác nhận.
          </p>
          <Field
            label="Tên cửa hàng"
            value={confirmName}
            onChange={(e) => {
              setConfirmName(e.target.value)
            }}
          />
          <FormError
            message={status.close.isError ? errorMessage(status.close.error) : undefined}
          />
          <Button
            variant="destructive"
            className="h-11"
            disabled={status.close.isPending || confirmName.trim() !== store.name}
            onClick={() => {
              status.close.mutate(confirmName)
            }}
          >
            Đóng cửa hàng
          </Button>
        </section>
      )}
    </section>
  )
}
