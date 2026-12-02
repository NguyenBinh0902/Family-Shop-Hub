import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { Link, useNavigate } from 'react-router'
import { z } from 'zod'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { applyServerError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { api, ensureOk, unwrap } from '@/lib/api/client'
import { charCount, nfc } from '@/lib/text'

import { AuthCard } from './AuthCard'
import { homePath, useAuthConfig, useResetSession } from './session'

const phoneSchema = z.object({ phone: z.string().trim().min(1, 'Nhập số điện thoại') })
const resetSchema = z.object({
  code: z
    .string()
    .trim()
    .regex(/^\d{6}$/, 'Mã gồm 6 chữ số'),
  newPassword: z.string().refine((v) => charCount(v) >= 8, 'Mật khẩu cần ít nhất 8 ký tự'),
})

/** UC-02: request a code, then set a new password with it. */
export function ForgotPasswordPage() {
  const config = useAuthConfig()
  const [phone, setPhone] = useState<string | null>(null)

  if (config.data && !config.data.passwordResetEnabled) {
    return (
      <AuthCard title="Quên mật khẩu">
        <p>Chức năng này chưa sẵn sàng. Bạn hãy nhờ Chủ hộ hỗ trợ.</p>
        <Link className="text-primary underline" to="/login">
          Quay lại đăng nhập
        </Link>
      </AuthCard>
    )
  }
  return (
    <AuthCard title="Quên mật khẩu">
      {phone ? (
        <ResetStep
          phone={phone}
          onBack={() => {
            setPhone(null)
          }}
        />
      ) : (
        <PhoneStep onSent={setPhone} />
      )}
    </AuthCard>
  )
}

function PhoneStep({ onSent }: { onSent: (phone: string) => void }) {
  const form = useForm<z.infer<typeof phoneSchema>>({
    resolver: zodResolver(phoneSchema),
    defaultValues: { phone: '' },
  })
  const request = useMutation({
    mutationFn: async (phone: string) => {
      ensureOk(await api.POST('/auth/password-reset/request', { body: { phone } }))
      return phone
    },
    onSuccess: onSent,
    onError: (err) => {
      applyServerError(err, ['phone'], form.setError)
    },
  })
  const { errors } = form.formState
  return (
    <form
      className="flex flex-col gap-4"
      noValidate
      onSubmit={(e) =>
        void form.handleSubmit((v) => {
          request.mutate(v.phone)
        })(e)
      }
    >
      <FormError message={errors.root?.message} />
      <Field
        label="Số điện thoại"
        type="tel"
        inputMode="tel"
        autoComplete="username"
        error={errors.phone?.message}
        {...form.register('phone')}
      />
      <Button type="submit" className="h-11 text-base" disabled={request.isPending}>
        Gửi mã xác nhận
      </Button>
    </form>
  )
}

function ResetStep({ phone, onBack }: { phone: string; onBack: () => void }) {
  const navigate = useNavigate()
  const resetSession = useResetSession()
  const form = useForm<z.infer<typeof resetSchema>>({
    resolver: zodResolver(resetSchema),
    defaultValues: { code: '', newPassword: '' },
  })
  const reset = useMutation({
    mutationFn: async (v: z.infer<typeof resetSchema>) => {
      unwrap(
        await api.POST('/auth/password-reset/confirm', {
          body: { phone, code: v.code, newPassword: nfc(v.newPassword) },
        }),
      )
      return unwrap(await api.GET('/me'))
    },
    onSuccess: (me) => {
      resetSession(me)
      void navigate(homePath(me), { replace: true })
    },
    onError: (err) => {
      applyServerError(err, ['code', 'newPassword'], form.setError)
    },
  })
  const { errors } = form.formState
  return (
    <form
      className="flex flex-col gap-4"
      noValidate
      onSubmit={(e) =>
        void form.handleSubmit((v) => {
          reset.mutate(v)
        })(e)
      }
    >
      <p className="text-sm">
        Nếu số {phone} có tài khoản, mã 6 chữ số đã được gửi. Mã có hiệu lực 5 phút.
      </p>
      <FormError message={errors.root?.message} />
      <Field
        label="Mã xác nhận"
        inputMode="numeric"
        autoComplete="one-time-code"
        maxLength={6}
        error={errors.code?.message}
        {...form.register('code')}
      />
      <Field
        label="Mật khẩu mới"
        type="password"
        autoComplete="new-password"
        error={errors.newPassword?.message}
        {...form.register('newPassword')}
      />
      <Button type="submit" className="h-11 text-base" disabled={reset.isPending}>
        Đổi mật khẩu
      </Button>
      <Button type="button" variant="ghost" className="h-11" onClick={onBack}>
        Gửi lại mã
      </Button>
    </form>
  )
}
