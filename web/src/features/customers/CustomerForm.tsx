import { useState } from 'react'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { ApiError } from '@/lib/api/client'
import { charCount } from '@/lib/text'

import type { CustomerInput } from './api'

/**
 * Name, phone and note of a customer, for adding (UC-22) and editing (Q2).
 * The server checks the phone and says when it belongs to someone else
 * (PHONE_TAKEN).
 */
export function CustomerForm(props: {
  initial?: CustomerInput
  submitLabel: string
  pending: boolean
  error: unknown
  onSubmit: (body: CustomerInput) => void
  onCancel?: () => void
}) {
  const [form, setForm] = useState({
    name: props.initial?.name ?? '',
    phone: props.initial?.phone ?? '',
    note: props.initial?.note ?? '',
  })
  const [local, setLocal] = useState<Partial<Record<string, string>>>({})
  const error = (f: string) => local[f] ?? fieldError(props.error, f)
  // The phone is someone else's: said next to the phone, not at the top.
  const phoneTaken = props.error instanceof ApiError && props.error.code === 'PHONE_TAKEN'

  function submit() {
    const name = form.name.trim()
    const problems: Record<string, string> = {}
    if (!name) problems.name = 'Nhập tên khách'
    else if (charCount(name) > 120) problems.name = 'Tên dài quá 120 ký tự'
    if (charCount(form.note.trim()) > 500) problems.note = 'Ghi chú dài quá 500 ký tự'
    setLocal(problems)
    if (Object.keys(problems).length > 0) return
    const body: CustomerInput = { name, note: form.note.trim() }
    if (form.phone.trim()) body.phone = form.phone.trim()
    props.onSubmit(body)
  }

  return (
    <div className="flex flex-col gap-3">
      <Field
        label="Tên khách"
        autoComplete="off"
        value={form.name}
        error={error('name')}
        onChange={(e) => {
          setForm({ ...form, name: e.target.value })
        }}
      />
      <Field
        label="Số điện thoại"
        inputMode="tel"
        autoComplete="off"
        hint="Không bắt buộc"
        value={form.phone}
        error={error('phone') ?? (phoneTaken ? 'Số này là của khách khác' : undefined)}
        onChange={(e) => {
          setForm({ ...form, phone: e.target.value })
        }}
      />
      <Field
        label="Ghi chú"
        hint="Không bắt buộc"
        value={form.note}
        error={error('note')}
        onChange={(e) => {
          setForm({ ...form, note: e.target.value })
        }}
      />
      <FormError message={phoneTaken ? undefined : formError(props.error)} />
      <div className={props.onCancel ? 'grid grid-cols-2 gap-2' : 'flex flex-col'}>
        {props.onCancel && (
          <Button variant="outline" className="h-11" onClick={props.onCancel}>
            Hủy
          </Button>
        )}
        <Button className="h-11" disabled={props.pending} onClick={submit}>
          {props.pending ? 'Đang lưu…' : props.submitLabel}
        </Button>
      </div>
    </div>
  )
}
