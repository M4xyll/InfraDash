import { AnimatePresence, motion } from 'motion/react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useNavigate } from 'react-router'

import { hasCode, isApiError, isConnectionError } from '@/api/errors'
import { useZodForm } from '@/components/forms/useZodForm'
import { Skeleton } from '@/components/ui/Skeleton'
import { notify } from '@/components/ui/toast'
import { toSupportedLanguage } from '@/i18n/resources'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'

import { useSetup, useSetupStatus } from '../api'
import { AuthCard, AuthLayout } from '../components/AuthLayout'
import { ConnectionNotice } from '../components/ConnectionNotice'
import {
  SETUP_FIELD_STEP,
  setupAccountSchema,
  setupInstanceSchema,
  setupTokenSchema,
  type SetupInstanceValues,
} from '../schemas'
import { AccountStep } from '../setup/AccountStep'
import { InstanceStep } from '../setup/InstanceStep'
import { SetupComplete } from '../setup/SetupComplete'
import { StepIndicator } from '../setup/StepIndicator'
import { SETUP_STEPS } from '../setup/steps'
import { TokenStep } from '../setup/TokenStep'

type Step = 0 | 1 | 2

const slide = {
  enter: (dir: number) => ({ opacity: 0, x: dir * 28 }),
  center: { opacity: 1, x: 0 },
  exit: (dir: number) => ({ opacity: 0, x: dir * -28 }),
}

/** `/setup`: first-run wizard creating the administrator and naming the instance. */
export function SetupPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const status = useSetupStatus()
  const setup = useSetup()
  const [step, setStep] = useState<Step>(0)
  const [direction, setDirection] = useState(1)
  const [submitted, setSubmitted] = useState(false)
  const [completedName, setCompletedName] = useState<string | null>(null)
  useDocumentTitle(t('auth:setup.documentTitle'))

  const tokenForm = useZodForm(setupTokenSchema, { defaultValues: { setup_token: '' } })
  const accountForm = useZodForm(setupAccountSchema, {
    defaultValues: {
      email: '',
      username: '',
      display_name: '',
      password: '',
      confirm_password: '',
    },
  })
  const instanceForm = useZodForm(setupInstanceSchema, {
    defaultValues: { instance_name: '', locale: toSupportedLanguage(i18n.language) },
  })

  if (status.data && !status.data.needs_setup && !submitted) return <Navigate to="/login" replace />

  const goTo = (next: Step) => {
    setDirection(next >= step ? 1 : -1)
    setStep(next)
  }

  /** Puts 422 details on the step that owns each field; returns the first step hit. */
  const applyFieldErrors = (details: Record<string, string>): Step | null => {
    let first: Step | null = null
    for (const [field, message] of Object.entries(details)) {
      const owner = SETUP_FIELD_STEP[field]
      if (owner === undefined) continue
      const error = { type: 'server', message }
      if (owner === 0) tokenForm.setError(field as 'setup_token', error)
      else if (owner === 1) accountForm.setError(field as 'email', error)
      else instanceForm.setError(field as 'instance_name', error)
      first = first === null ? owner : (Math.min(first, owner) as Step)
    }
    return first
  }

  const create = async (instance: SetupInstanceValues) => {
    const token = tokenForm.getValues()
    const account = accountForm.getValues()
    setSubmitted(true)
    try {
      await setup.mutateAsync({
        setup_token: token.setup_token.trim(),
        email: account.email.trim(),
        username: account.username.trim(),
        display_name: account.display_name.trim(),
        password: account.password,
        instance_name: instance.instance_name.trim(),
        locale: instance.locale,
      })
      if (toSupportedLanguage(i18n.language) !== instance.locale)
        void i18n.changeLanguage(instance.locale)
      setCompletedName(instance.instance_name.trim())
    } catch (error) {
      setSubmitted(false)
      if (hasCode(error, 'invalid_token')) {
        goTo(0)
        tokenForm.setError('setup_token', { type: 'server', message: 'auth:setup.token.invalid' })
        return
      }
      if (hasCode(error, 'setup_completed')) {
        notify.info(t('auth:setup.alreadyCompleted'))
        void navigate('/login', { replace: true })
        return
      }
      if (isApiError(error) && error.isValidationError) {
        const first = applyFieldErrors(error.details)
        if (first !== null) {
          goTo(first)
          return
        }
      }
      throw error
    }
  }

  if (completedName !== null) {
    return (
      <AuthLayout>
        <motion.section
          initial={{ opacity: 0, scale: 0.98 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
          className="overflow-hidden rounded-xl border border-line bg-surface-1/90 shadow-lg backdrop-blur-md"
        >
          <SetupComplete instanceName={completedName} />
        </motion.section>
      </AuthLayout>
    )
  }

  const account = accountForm.getValues()
  const key = SETUP_STEPS[step]

  return (
    <AuthLayout width="wide">
      <AuthCard
        eyebrow={<StepIndicator current={step} />}
        title={t(`auth:setup.${key}.title`)}
        description={t(`auth:setup.${key}.description`)}
      >
        {isConnectionError(status.error) ? (
          <ConnectionNotice onRetry={() => void status.refetch()} retrying={status.isFetching} />
        ) : null}
        {status.isPending ? (
          <div className="flex flex-col gap-3" aria-hidden>
            <Skeleton className="h-28" />
            <Skeleton className="h-10" />
          </div>
        ) : (
          <div className="relative">
            <AnimatePresence mode="wait" initial={false} custom={direction}>
              <motion.div
                key={step}
                custom={direction}
                variants={slide}
                initial="enter"
                animate="center"
                exit="exit"
                transition={{ duration: 0.22, ease: [0.22, 1, 0.36, 1] }}
              >
                {step === 0 ? <TokenStep form={tokenForm} onNext={() => goTo(1)} /> : null}
                {step === 1 ? (
                  <AccountStep form={accountForm} onNext={() => goTo(2)} onBack={() => goTo(0)} />
                ) : null}
                {step === 2 ? (
                  <InstanceStep
                    form={instanceForm}
                    onSubmit={create}
                    onBack={() => goTo(1)}
                    summary={{
                      name: account.display_name.trim() || account.username,
                      email: account.email,
                    }}
                  />
                ) : null}
              </motion.div>
            </AnimatePresence>
          </div>
        )}
      </AuthCard>
    </AuthLayout>
  )
}
