import { LogIn } from 'lucide-react'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useNavigate, useSearchParams } from 'react-router'

import { hasStatus, isConnectionError } from '@/api/errors'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormPasswordField } from '@/components/forms/FormPasswordField'
import { FormTextField } from '@/components/forms/FormTextField'
import { SubmitButton } from '@/components/forms/SubmitButton'
import { useZodForm } from '@/components/forms/useZodForm'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'

import { useLogin, useMe, useSetupStatus } from '../api'
import { AuthCard, AuthLayout } from '../components/AuthLayout'
import { ConnectionNotice } from '../components/ConnectionNotice'
import { loginPath, safeNext } from '../lib/nextParam'
import { loginSchema } from '../schemas'

/** `/login`: email or username + password, then 2FA when enabled. */
export function LoginPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const next = safeNext(params.get('next')) ?? '/'
  const setup = useSetupStatus()
  const me = useMe()
  const login = useLogin()
  const form = useZodForm(loginSchema, { defaultValues: { login: '', password: '' } })
  useDocumentTitle(t('auth:login.documentTitle'))

  const { setFocus } = form
  useEffect(() => {
    setFocus('login')
  }, [setFocus])

  if (setup.data?.needs_setup) return <Navigate to="/setup" replace />
  if (me.data) return <Navigate to={next} replace />

  const offline = isConnectionError(setup.error) || isConnectionError(me.error)
  const retry = () => {
    void setup.refetch()
    void me.refetch()
  }

  return (
    <AuthLayout>
      <AuthCard
        title={t('auth:login.title')}
        description={t('auth:login.description')}
        footer={t('auth:login.forgotPassword')}
      >
        {offline ? (
          <ConnectionNotice onRetry={retry} retrying={setup.isFetching || me.isFetching} />
        ) : null}
        <Form
          form={form}
          onSubmit={async (values) => {
            try {
              const result = await login.mutateAsync({
                login: values.login.trim(),
                password: values.password,
              })
              void navigate(result.mfa_required ? loginPath(next, '/login/2fa') : next, {
                replace: true,
              })
            } catch (error) {
              if (hasStatus(error, 401)) {
                form.setError('root.server', {
                  type: 'server',
                  message: t('auth:login.invalidCredentials'),
                })
                form.resetField('password')
                setFocus('password')
                return
              }
              throw error
            }
          }}
        >
          <FormError />
          <FormTextField
            control={form.control}
            name="login"
            label={t('auth:login.login')}
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            size="lg"
            required
          />
          <FormPasswordField
            control={form.control}
            name="password"
            label={t('auth:login.password')}
            autoComplete="current-password"
            size="lg"
            required
          />
          <SubmitButton size="lg" icon={<LogIn />} className="mt-2 w-full">
            {t('auth:login.submit')}
          </SubmitButton>
        </Form>
      </AuthCard>
    </AuthLayout>
  )
}
