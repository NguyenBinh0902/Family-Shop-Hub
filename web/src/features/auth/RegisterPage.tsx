import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { Link, useNavigate } from 'react-router'
import { z } from 'zod'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { applyServerError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { api, ApiError, unwrap } from '@/lib/api/client'
import { charCount, nfc } from '@/lib/text'

import { AuthCard } from './AuthCard'
import { homePath, pendingInvitation, useResetSession } from './session'

const base = {
  displayName: z.string().trim().min(1, 'Nhập họ tên').max(80, 'Dài tối đa 80 ký tự'),
  phone: z.string().trim().min(1, 'Nhập số điện thoại'),
  password: z
    .string()
    .refine((v) => charCount(v) >= 8, 'Mật khẩu cần ít nhất 8 ký tự')
    .refine((v) => charCount(v) <= 128, 'Mật khẩu dài tối đa 128 ký tự'),
}
const withHousehold = z.object({
  ...base,
  householdName: z.string().trim().min(1, 'Nhập tên hộ').max(120, 'Dài tối đa 120 ký tự'),
})
type Values = z.infer<typeof withHousehold>

/**
 * UC-01, or UC-03 for someone invited without an account: then the invitation
 * replaces the household name.
 */
export function RegisterPage() {
  const navigate = useNavigate()
  const resetSession = useResetSession()
  const invitation = pendingInvitation.get()
  const form = useForm<Values>({
    resolver: zodResolver(
      invitation ? withHousehold.extend({ householdName: z.string() }) : withHousehold,
    ),
    defaultValues: { displayName: '', phone: '', password: '', householdName: '' },
  })

  const register = useMutation({
    mutationFn: async (v: Values) => {
      const common = { displayName: v.displayName, phone: v.phone, password: nfc(v.password) }
      unwrap(
        await api.POST('/auth/register', {
          body: invitation
            ? { ...common, invitationCode: invitation }
            : { ...common, householdName: v.householdName },
        }),
      )
      return unwrap(await api.GET('/me'))
    },
    onSuccess: (me) => {
      pendingInvitation.clear()
      resetSession(me)
      // UC-01 then leads to creating the first store; someone who joined
      // through an invitation goes where the invitation put them.
      const created = invitation ? undefined : me.households[0]
      void navigate(created ? `/households/${created.id}/stores/new` : homePath(me), {
        replace: true,
      })
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code?.startsWith('INVITATION_')) pendingInvitation.clear()
      applyServerError(err, ['displayName', 'phone', 'password', 'householdName'], form.setError)
    },
  })

  const { errors } = form.formState
  return (
    <AuthCard title={invitation ? 'Tạo tài khoản để tham gia' : 'Đăng ký'}>
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={(e) =>
          void form.handleSubmit((v) => {
            register.mutate(v)
          })(e)
        }
      >
        <FormError message={errors.root?.message} />
        <Field
          label="Họ tên"
          autoComplete="name"
          error={errors.displayName?.message}
          {...form.register('displayName')}
        />
        <Field
          label="Số điện thoại"
          type="tel"
          inputMode="tel"
          autoComplete="username"
          error={errors.phone?.message}
          {...form.register('phone')}
        />
        <Field
          label="Mật khẩu"
          type="password"
          autoComplete="new-password"
          hint="Ít nhất 8 ký tự"
          error={errors.password?.message}
          {...form.register('password')}
        />
        {!invitation && (
          <Field
            label="Tên hộ kinh doanh"
            hint="Ví dụ: Nhà Nguyễn. Sửa được sau."
            error={errors.householdName?.message}
            {...form.register('householdName')}
          />
        )}
        <Button type="submit" className="h-11 text-base" disabled={register.isPending}>
          {register.isPending
            ? 'Đang tạo tài khoản…'
            : invitation
              ? 'Tạo tài khoản và tham gia'
              : 'Đăng ký'}
        </Button>
      </form>
      <p className="text-sm">
        Đã có tài khoản?{' '}
        <Link
          className="text-primary underline"
          to={invitation ? '/login?next=%2Finvite' : '/login'}
        >
          Đăng nhập
        </Link>
      </p>
    </AuthCard>
  )
}
