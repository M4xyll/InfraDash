import { KeyRound, ShieldCheck, Smartphone } from 'lucide-react'
import { AnimatePresence, motion, useAnimate, useReducedMotion } from 'motion/react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useNavigate, useSearchParams } from 'react-router'

import { hasCode, hasStatus, isApiError, isConnectionError } from '@/api/errors'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormTextField } from '@/components/forms/FormTextField'
import { SubmitButton } from '@/components/forms/SubmitButton'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { notify } from '@/components/ui/toast'
import { describeError } from '@/lib/errorMessage'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'

import { useLogout, useMe, useVerifyTwoFactor } from '../api'
import { AuthCard, AuthLayout } from '../components/AuthLayout'
import { ConnectionNotice } from '../components/ConnectionNotice'
import { OtpInput } from '../components/OtpInput'
import { loginPath, safeNext } from '../lib/nextParam'
import { otpDigits } from '../lib/otp'
import { recoveryCodeSchema } from '../schemas'

type Mode = 'totp' | 'recovery'

/** `/login/2fa`: second factor for an MFA-pending session. */
export function TwoFactorPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const next = safeNext(params.get('next')) ?? '/'
  const me = useMe()
  const logout = useLogout()
  const [mode, setMode] = useState<Mode>('totp')
  useDocumentTitle(t('auth:twoFactor.documentTitle'))

  if (me.data) return <Navigate to={next} replace />
  if (isApiError(me.error) && me.error.status === 401 && me.error.code !== 'mfa_required') {
    return <Navigate to={loginPath(next)} replace />
  }

  /** Session gone (expired, too many attempts): start over. */
  const restart = () => {
    notify.warning(t('auth:twoFactor.expired'))
    void navigate(loginPath(next), { replace: true })
  }

  return (
    <AuthLayout>
      <AuthCard
        title={t('auth:twoFactor.title')}
        description={
          mode === 'totp'
            ? t('auth:twoFactor.description')
            : t('auth:twoFactor.recoveryDescription')
        }
        footer={
          <div className="flex flex-wrap items-center justify-between gap-2">
            <button
              type="button"
              onClick={() => setMode(mode === 'totp' ? 'recovery' : 'totp')}
              className="inline-flex items-center gap-1.5 rounded-sm font-medium text-fg-muted transition-colors hover:text-fg"
            >
              {mode === 'totp' ? (
                <KeyRound className="size-3.5" aria-hidden />
              ) : (
                <Smartphone className="size-3.5" aria-hidden />
              )}
              {mode === 'totp' ? t('auth:twoFactor.useRecovery') : t('auth:twoFactor.useTotp')}
            </button>
            <button
              type="button"
              onClick={() =>
                logout.mutate(undefined, {
                  onSettled: () => void navigate('/login', { replace: true }),
                })
              }
              className="rounded-sm text-fg-subtle transition-colors hover:text-fg"
            >
              {t('auth:twoFactor.otherAccount')}
            </button>
          </div>
        }
      >
        {isConnectionError(me.error) ? (
          <ConnectionNotice onRetry={() => void me.refetch()} retrying={me.isFetching} />
        ) : null}
        <AnimatePresence mode="wait" initial={false}>
          <motion.div
            key={mode}
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
          >
            {mode === 'totp' ? (
              <TotpForm next={next} onRestart={restart} />
            ) : (
              <RecoveryForm next={next} onRestart={restart} />
            )}
          </motion.div>
        </AnimatePresence>
      </AuthCard>
    </AuthLayout>
  )
}

interface StepFormProps {
  next: string
  onRestart: () => void
}

function TotpForm({ next, onRestart }: StepFormProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const labelId = useId()
  const errorId = useId()
  const verify = useVerifyTwoFactor()
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [scope, animate] = useAnimate<HTMLDivElement>()
  const reduce = useReducedMotion()

  const submit = async (value: string) => {
    const digits = otpDigits(value)
    if (digits.length !== 6 || verify.isPending) return
    setError(null)
    try {
      await verify.mutateAsync({ code: digits })
      void navigate(next, { replace: true })
    } catch (err) {
      if (hasStatus(err, 422)) {
        setError(t('auth:twoFactor.invalidCode'))
        setCode('')
        if (!reduce) void animate(scope.current, { x: [0, -7, 6, -4, 3, 0] }, { duration: 0.36 })
        scope.current?.querySelector('input')?.focus()
      } else if (hasStatus(err, 401)) onRestart()
      else if (hasCode(err, 'conflict')) void navigate(next, { replace: true })
      else setError(describeError(err, t).title)
    }
  }

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        void submit(code)
      }}
    >
      <div className="flex flex-col gap-2">
        <span id={labelId} className="flex items-center gap-1.5 text-sm font-medium text-fg">
          <ShieldCheck className="size-4 text-fg-subtle" aria-hidden />
          {t('auth:twoFactor.codeLabel')}
        </span>
        <div ref={scope}>
          <OtpInput
            value={code}
            onChange={(v) => {
              setCode(v)
              if (error) setError(null)
            }}
            onComplete={(v) => void submit(v)}
            disabled={verify.isPending}
            invalid={Boolean(error)}
            focusOnMount
            labelledBy={labelId}
            describedBy={error ? errorId : undefined}
          />
        </div>
        <p id={errorId} role={error ? 'alert' : undefined} className="min-h-5 text-sm text-down">
          {error}
        </p>
      </div>
      <Button
        type="submit"
        variant="primary"
        size="lg"
        className="w-full"
        disabled={otpDigits(code).length !== 6}
        loading={verify.isPending}
      >
        {t('auth:twoFactor.submit')}
      </Button>
    </form>
  )
}

function RecoveryForm({ next, onRestart }: StepFormProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const verify = useVerifyTwoFactor()
  const form = useZodForm(recoveryCodeSchema, { defaultValues: { code: '' } })
  return (
    <Form
      form={form}
      onSubmit={async (values) => {
        try {
          await verify.mutateAsync({ code: values.code })
          void navigate(next, { replace: true })
        } catch (err) {
          if (hasStatus(err, 422)) {
            form.setError('code', {
              type: 'server',
              message: t('auth:twoFactor.invalidRecoveryCode'),
            })
            return
          }
          if (hasStatus(err, 401)) return onRestart()
          throw err
        }
      }}
    >
      <FormError />
      <FormTextField
        control={form.control}
        name="code"
        label={t('auth:twoFactor.recoveryLabel')}
        description={t('auth:twoFactor.recoveryHint')}
        placeholder="abcd-efgh-23"
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        mono
        size="lg"
        required
      />
      <SubmitButton size="lg" className="w-full">
        {t('auth:twoFactor.submit')}
      </SubmitButton>
    </Form>
  )
}
