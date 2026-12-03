import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { z } from 'zod'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { applyServerError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { api, unwrap } from '@/lib/api/client'
import { nfc, safeNext } from '@/lib/text'

import { AuthCard } from './AuthCard'
import { homePath, useAuthConfig, useResetSession, type Me } from './session'

const schema = z.object({
  phone: z.string().trim().min(1, 'Nhập số điện thoại'),
  password: z.string().min(1, 'Nhập mật khẩu'),
})
type Values = z.infer<typeof schema>

export function LoginPage() {
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const resetSession = useResetSession()
  const config = useAuthConfig()
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { phone: '', password: '' },
  })

  const login = useMutation({
    mutationFn: async (v: Values) => {
      unwrap(await api.POST('/auth/login', { body: { phone: v.phone, password: nfc(v.password) } }))
      return unwrap(await api.GET('/me'))
    },
    onSuccess: (me: Me) => {
      resetSession(me)
      void navigate(safeNext(params.get('next')) ?? homePath(me), { replace: true })
    },
    onError: (err) => {
      applyServerError(err, ['phone', 'password'], form.setError)
    },
  })

  const { errors } = form.formState
  return (
    <AuthCard title="Đăng nhập">
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={(e) =>
          void form.handleSubmit((v) => {
            login.mutate(v)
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
        <Field
          label="Mật khẩu"
          type="password"
          autoComplete="current-password"
          error={errors.password?.message}
          {...form.register('password')}
        />
        <Button type="submit" className="h-11 text-base" disabled={login.isPending}>
          {login.isPending ? 'Đang đăng nhập…' : 'Đăng nhập'}
        </Button>
      </form>
      <div className="flex flex-col gap-2 text-sm">
        {config.data?.passwordResetEnabled && (
          <Link className="text-primary py-2 underline" to="/forgot-password">
            Quên mật khẩu?
          </Link>
        )}
        <p>
          Chưa có tài khoản?{' '}
          <Link className="text-primary underline" to="/register">
            Đăng ký
          </Link>
        </p>
      </div>
    </AuthCard>
  )
}
