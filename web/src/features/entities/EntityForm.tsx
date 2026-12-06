import { useState } from 'react'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { ApiError, errorMessage } from '@/lib/api/client'

import type { EntityInfo } from './api'

type Props = {
  initial: EntityInfo
  submitLabel: string
  pending: boolean
  error: unknown
  onSubmit: (info: EntityInfo) => void
}

/** The fields of a business entity (UC-05), shared by create and edit. */
export function EntityForm({ initial, submitLabel, pending, error, onSubmit }: Props) {
  const [form, setForm] = useState({
    legalName: initial.legalName,
    ownerName: initial.ownerName,
    taxCode: initial.taxCode ?? '',
    address: initial.address ?? '',
  })
  const fieldError = (field: string) =>
    error instanceof ApiError
      ? error.problem?.errors?.find((e) => e.field === field)?.message
      : undefined
  const hasFieldErrors = error instanceof ApiError && (error.problem?.errors?.length ?? 0) > 0
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        onSubmit(form)
      }}
    >
      <Field
        label="Tên hộ kinh doanh"
        value={form.legalName}
        error={fieldError('legalName')}
        onChange={(e) => {
          setForm({ ...form, legalName: e.target.value })
        }}
      />
      <Field
        label="Người đứng tên"
        value={form.ownerName}
        error={fieldError('ownerName')}
        onChange={(e) => {
          setForm({ ...form, ownerName: e.target.value })
        }}
      />
      <Field
        label="Mã số thuế"
        inputMode="numeric"
        hint="10 đến 13 chữ số; để trống nếu chưa có"
        value={form.taxCode}
        error={fieldError('taxCode')}
        onChange={(e) => {
          setForm({ ...form, taxCode: e.target.value })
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
      <FormError message={error && !hasFieldErrors ? errorMessage(error) : undefined} />
      <Button type="submit" className="h-11 text-base" disabled={pending}>
        {submitLabel}
      </Button>
    </form>
  )
}
