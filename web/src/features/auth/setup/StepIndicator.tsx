import { Check } from 'lucide-react'
import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { SETUP_STEPS } from './steps'

/** Numbered progress of the setup wizard (the steps are a real sequence). */
export function StepIndicator({ current }: { current: number }) {
  const { t } = useTranslation()
  return (
    <ol className="mb-2 flex items-center gap-2" aria-label={t('auth:setup.progress')}>
      {SETUP_STEPS.map((step, i) => {
        const done = i < current
        const active = i === current
        return (
          <Fragment key={step}>
            {i > 0 ? (
              <li aria-hidden className="relative h-px min-w-4 flex-1 overflow-hidden bg-line">
                <span
                  className={cn(
                    'absolute inset-0 origin-left bg-accent transition-transform duration-300 ease-out',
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
                  active ? 'text-fg' : 'hidden text-fg-subtle sm:inline',
                )}
              >
                {t(`auth:setup.steps.${step}`)}
                {done ? <span className="sr-only"> ({t('auth:setup.stepDone')})</span> : null}
              </span>
            </li>
          </Fragment>
        )
      })}
    </ol>
  )
}
