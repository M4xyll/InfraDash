import { Check } from 'lucide-react'
import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { stepIndex, WIZARD_STEPS, type WizardStep } from '../../lib/wizard'

/** Numbered steps of the "Add an agent" flow; the last turns into a check on success. */
export function WizardProgress({ step }: { step: WizardStep }) {
  const { t } = useTranslation('agents')
  const current = stepIndex(step)
  const finished = step === 'connected'
  return (
    <ol className="flex items-center gap-2" aria-label={t('wizard.progress')}>
      {WIZARD_STEPS.map((key, i) => {
        const done = i < current || finished
        const active = i === current && !finished
        return (
          <Fragment key={key}>
            {i > 0 ? (
              <li aria-hidden className="relative h-px min-w-3 flex-1 overflow-hidden bg-line">
                <span
                  className={cn(
                    'absolute inset-0 origin-left bg-accent transition-transform duration-300 ease-out motion-reduce:transition-none',
                    i <= current ? 'scale-x-100' : 'scale-x-0',
                  )}
                />
              </li>
            ) : null}
            <li
              aria-current={active ? 'step' : undefined}
              className="flex shrink-0 items-center gap-2"
            >
              <span
                className={cn(
                  'grid size-6 place-items-center rounded-full border numeric text-xs font-semibold transition-colors duration-200',
                  done && 'border-accent bg-accent text-accent-fg',
                  active && 'border-accent bg-accent-soft text-accent-ink',
                  !done && !active && 'border-line-strong text-fg-subtle',
                )}
              >
                {done ? <Check className="size-3.5" strokeWidth={2.5} aria-hidden /> : i + 1}
              </span>
              <span
                className={cn(
                  'text-xs font-medium',
                  active ? 'text-fg' : 'hidden text-fg-subtle md:inline',
                )}
              >
                {t(`wizard.steps.${key}`)}
                {done ? <span className="sr-only"> ({t('wizard.stepDone')})</span> : null}
              </span>
            </li>
          </Fragment>
        )
      })}
    </ol>
  )
}
