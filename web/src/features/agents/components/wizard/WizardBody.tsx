import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useReducer, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { isApiError } from '@/api/errors'
import { DialogContent } from '@/components/ui/Dialog'
import { describeError } from '@/lib/errorMessage'

import { useCreateEnrollmentToken } from '../../api'
import { buildEnrollmentRequest, serverUrlOf } from '../../lib/enrollment'
import { initialWizardState, optionsError, targetError, wizardReducer } from '../../lib/wizard'

import { ConnectedStep } from './ConnectedStep'
import { InstallStep } from './InstallStep'
import { OptionsStep } from './OptionsStep'
import { TargetStep } from './TargetStep'
import { useEnrollmentWatcher } from './useEnrollmentWatcher'
import { WaitingStep } from './WaitingStep'
import { WizardFooter } from './WizardFooter'
import { WizardProgress } from './WizardProgress'

const slide = {
  enter: (dir: number) => ({ opacity: 0, x: dir * 28 }),
  center: { opacity: 1, x: 0 },
  exit: (dir: number) => ({ opacity: 0, x: dir * -28 }),
}

export interface WizardBodyProps {
  /** Told whether closing now needs confirmation (the one-time command is on screen). */
  onLockChange: (locked: boolean) => void
  icon: ReactNode
  onClose: () => void
  onFinish: () => void
}

/** Dialog content of the wizard: state machine, steps and footer actions. */
export function WizardBody({ onLockChange, icon, onClose, onFinish }: WizardBodyProps) {
  const { t } = useTranslation('agents')
  const [state, dispatch] = useReducer(wizardReducer, undefined, initialWizardState)
  const [tried, setTried] = useState(false)
  const create = useCreateEnrollmentToken()
  const { step, draft, enrollment } = state
  const watch = useEnrollmentWatcher(
    enrollment,
    step === 'install' || step === 'waiting',
    (enrolled) => dispatch({ type: 'enrolled', enrolled }),
  )

  // The one-time command is lost on close: confirm while it is on screen.
  useEffect(() => {
    onLockChange(step === 'install' || step === 'waiting')
    return () => onLockChange(false)
  }, [onLockChange, step])

  const update = (patch: Partial<typeof draft>) => dispatch({ type: 'update', patch })
  const next = () => {
    if (targetError(draft)) {
      setTried(true)
      return
    }
    setTried(false)
    dispatch({ type: 'next' })
  }
  const generate = async () => {
    if (optionsError(draft)) {
      setTried(true)
      return
    }
    try {
      const response = await create.mutateAsync(buildEnrollmentRequest(draft))
      dispatch({ type: 'created', enrollment: response })
    } catch {
      // Shown inline by OptionsStep from `create.error`.
    }
  }

  const serverError = create.error ? errorText(create.error, t) : null
  return (
    <DialogContent
      size="xl"
      icon={icon}
      title={t('wizard.title')}
      description={t(`wizard.descriptions.${step}`)}
      footer={
        <WizardFooter
          state={state}
          creating={create.isPending}
          onClose={onClose}
          onFinish={onFinish}
          onBack={() => dispatch({ type: 'back' })}
          onNext={next}
          onGenerate={() => void generate()}
          onReset={() => {
            create.reset()
            dispatch({ type: 'reset' })
          }}
        />
      }
    >
      <div className="mb-5 border-b border-line-subtle pb-4">
        <WizardProgress step={step} />
      </div>
      <div className="relative overflow-x-clip">
        <AnimatePresence mode="wait" initial={false} custom={state.direction}>
          <motion.div
            key={step}
            custom={state.direction}
            variants={slide}
            initial="enter"
            animate="center"
            exit="exit"
            transition={{ duration: 0.22, ease: [0.22, 1, 0.36, 1] }}
          >
            {step === 'target' ? (
              <TargetStep
                draft={draft}
                onChange={update}
                error={tried ? targetError(draft) : null}
              />
            ) : null}
            {step === 'options' ? (
              <OptionsStep
                draft={draft}
                onChange={update}
                error={tried ? optionsError(draft) : null}
                serverError={serverError}
              />
            ) : null}
            {step === 'install' && enrollment ? (
              <InstallStep draft={draft} enrollment={enrollment} />
            ) : null}
            {step === 'waiting' ? (
              <WaitingStep
                token={watch.token}
                serverUrl={enrollment ? serverUrlOf(enrollment.install.command) : null}
              />
            ) : null}
            {step === 'connected' && state.enrolled ? (
              <ConnectedStep enrolled={state.enrolled} token={watch.token} />
            ) : null}
          </motion.div>
        </AnimatePresence>
      </div>
    </DialogContent>
  )
}

/** Error of the token creation, with 422 details spelled out. */
function errorText(error: unknown, t: Parameters<typeof describeError>[1]): string {
  const { title, description } = describeError(error, t)
  const details =
    isApiError(error) && error.isValidationError
      ? Object.values(error.details).join('\n')
      : (description ?? '')
  return details ? `${title}\n${details}` : title
}
