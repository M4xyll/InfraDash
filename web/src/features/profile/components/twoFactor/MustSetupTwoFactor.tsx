import { ArrowRight, ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/Button'
import { cn } from '@/lib/cn'

export interface MustSetupTwoFactorProps {
  /** Opens the enrolment dialog. */
  onStart: () => void
  disabled?: boolean
  className?: string
}

/**
 * Shown while the instance requires 2FA and this account has none: the
 * server rejects most requests until it is set up, so the page leads with
 * what to do and how long it takes.
 */
export function MustSetupTwoFactor({ onStart, disabled, className }: MustSetupTwoFactorProps) {
  const { t } = useTranslation('profile')
  const steps = [t('mustSetup.step1'), t('mustSetup.step2'), t('mustSetup.step3')]
  return (
    <section
      aria-labelledby="must-setup-2fa-title"
      className={cn(
        'flex flex-col gap-4 rounded-lg border border-degraded/40 bg-degraded-soft p-4 sm:p-5 lg:flex-row lg:items-center lg:gap-8',
        className,
      )}
    >
      <div className="flex min-w-0 flex-1 items-start gap-3">
        <span className="grid size-9 shrink-0 place-items-center rounded-md border border-degraded/40 bg-surface-1 text-degraded">
          <ShieldAlert className="size-4" aria-hidden />
        </span>
        <div className="min-w-0">
          <h2 id="must-setup-2fa-title" className="text-md font-semibold text-fg">
            {t('mustSetup.title')}
          </h2>
          <p className="mt-0.5 text-sm text-fg-muted">{t('mustSetup.description')}</p>
          <ol className="mt-3 flex flex-col gap-1.5 text-sm text-fg-muted sm:flex-row sm:flex-wrap sm:gap-x-5">
            {steps.map((step, i) => (
              <li key={step} className="flex items-center gap-2">
                <span
                  aria-hidden
                  className="grid size-5 shrink-0 place-items-center rounded-full bg-surface-1 font-mono text-2xs text-fg"
                >
                  {i + 1}
                </span>
                {step}
              </li>
            ))}
          </ol>
        </div>
      </div>
      <Button
        variant="primary"
        size="lg"
        onClick={onStart}
        disabled={disabled}
        className="self-start lg:self-center"
      >
        {t('mustSetup.action')}
        <ArrowRight aria-hidden />
      </Button>
    </section>
  )
}
