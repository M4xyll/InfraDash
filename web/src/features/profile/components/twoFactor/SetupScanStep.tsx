import { CircleAlert, Smartphone } from 'lucide-react'
import { useId, useMemo, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'

import type { TwoFactorSetupResponse } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { CopyButton } from '@/components/ui/CopyButton'
import { QrCode } from '@/features/admin/components/shared/QrCode'
import { OtpInput } from '@/features/auth/components/OtpInput'
import { otpDigits } from '@/features/auth/lib/otp'
import { describeError } from '@/lib/errorMessage'
import { EMPTY_VALUE } from '@/lib/format'

import { useEnableTwoFactor } from '../../api'
import { classifyTwoFactorError } from '../../lib/authErrors'
import { groupSecret, parseOtpAuth } from '../../lib/otpauth'
import { SetupStep } from './SetupStep'

const CODE_LENGTH = 6

export interface SetupScanStepProps {
  /** id of the <form>, so the dialog footer can submit it. */
  id: string
  setup: TwoFactorSetupResponse
  onEnabled: (recoveryCodes: string[]) => void
  /** Requests a new secret (the pending one expired). */
  onRestart: () => void
}

/** Scan (or type) the secret, then prove it works with a first code. */
export function SetupScanStep({ id, setup, onEnabled, onRestart }: SetupScanStepProps) {
  const { t } = useTranslation('profile')
  const enable = useEnableTwoFactor()
  const codeLabelId = useId()
  const errorId = useId()
  const [code, setCode] = useState('')
  const [error, setError] = useState<{ message: string; expired: boolean } | null>(null)
  // Remounting the input after a wrong code clears it and puts focus back on the first box.
  const [attempt, setAttempt] = useState(0)
  const info = useMemo(() => parseOtpAuth(setup.otpauth_url), [setup.otpauth_url])

  const verify = async (value: string) => {
    const digits = otpDigits(value)
    if (enable.isPending) return
    if (digits.length !== CODE_LENGTH) {
      setError({ message: t('twoFactor.setup.codeIncomplete'), expired: false })
      return
    }
    setError(null)
    try {
      const result = await enable.mutateAsync({ code: digits })
      onEnabled(result.recovery_codes)
    } catch (e) {
      const issue = classifyTwoFactorError(e)
      if (issue === 'invalidCode') {
        setError({ message: t('errors.invalidCode'), expired: false })
      } else if (issue === 'setupExpired') {
        setError({ message: t('errors.setupExpired'), expired: true })
      } else {
        const { title, description } = describeError(e, t)
        setError({ message: description ? `${title} ${description}` : title, expired: false })
      }
      setCode('')
      setAttempt((n) => n + 1)
    }
  }

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    void verify(code)
  }

  return (
    <form id={id} onSubmit={onSubmit} noValidate className="flex flex-col gap-5">
      <div className="flex flex-col gap-5 sm:flex-row sm:items-start">
        <div className="flex shrink-0 flex-col items-center gap-2">
          <QrCode
            value={setup.otpauth_url}
            label={t('twoFactor.setup.qrLabel')}
            className="w-44 sm:w-40"
          />
          {/* On a phone, the authenticator app is on the same device: a link beats a scan. */}
          <Button asChild size="sm" variant="ghost" className="sm:hidden">
            <a href={setup.otpauth_url}>
              <Smartphone aria-hidden />
              {t('twoFactor.setup.openApp')}
            </a>
          </Button>
        </div>
        <ol className="flex min-w-0 flex-1 flex-col gap-4">
          <SetupStep index={1} title={t('twoFactor.setup.scanTitle')}>
            <p className="text-sm text-fg-subtle">{t('twoFactor.setup.scanText')}</p>
          </SetupStep>
          <SetupStep index={2} title={t('twoFactor.setup.manualTitle')}>
            {/* Named on the group: ARIA prohibits naming a <code> element. */}
            <div
              role="group"
              aria-label={t('twoFactor.setup.secretLabel')}
              className="flex items-center gap-1 rounded-md border border-line bg-surface-inset py-1 pr-1 pl-2.5"
            >
              <code className="min-w-0 flex-1 font-mono text-xs break-all text-fg select-all">
                {groupSecret(setup.secret)}
              </code>
              <CopyButton value={setup.secret} size="xs" label={t('twoFactor.setup.copySecret')} />
            </div>
            <p className="text-xs text-fg-subtle">
              {t('twoFactor.setup.manualDetails', {
                account: info.account ?? EMPTY_VALUE,
                issuer: info.issuer ?? EMPTY_VALUE,
              })}
            </p>
          </SetupStep>
        </ol>
      </div>

      <ol start={3} className="border-t border-line-subtle pt-4">
        <SetupStep index={3} title={t('twoFactor.setup.codeTitle')} titleId={codeLabelId}>
          <div className="max-w-xs">
            <OtpInput
              key={attempt}
              value={code}
              onChange={(v) => {
                setCode(v)
                if (error && !error.expired) setError(null)
              }}
              onComplete={(v) => void verify(v)}
              length={CODE_LENGTH}
              disabled={enable.isPending}
              invalid={Boolean(error)}
              focusOnMount={attempt > 0}
              labelledBy={codeLabelId}
              describedBy={error ? errorId : undefined}
            />
          </div>
          {error ? (
            <div
              id={errorId}
              role="alert"
              className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs font-medium text-down"
            >
              <CircleAlert className="size-3.5 shrink-0" aria-hidden />
              <span>{error.message}</span>
              {error.expired ? (
                <Button size="xs" variant="outline" onClick={onRestart}>
                  {t('twoFactor.setup.restart')}
                </Button>
              ) : null}
            </div>
          ) : (
            <p className="text-xs text-fg-subtle">{t('twoFactor.setup.codeHint')}</p>
          )}
        </SetupStep>
      </ol>
    </form>
  )
}
