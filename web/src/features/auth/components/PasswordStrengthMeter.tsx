import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import {
  estimatePasswordStrength,
  type PasswordIssue,
  type PasswordScore,
} from '../lib/passwordStrength'

const SEGMENT_TONE: Record<PasswordScore, string> = {
  0: 'bg-down-solid',
  1: 'bg-down-solid',
  2: 'bg-degraded-solid',
  3: 'bg-up-solid',
  4: 'bg-up-solid',
}

const LABEL_TONE: Record<PasswordScore, string> = {
  0: 'text-down',
  1: 'text-down',
  2: 'text-degraded',
  3: 'text-up',
  4: 'text-up',
}

/** Issue reported first when several apply. */
const ISSUE_ORDER: PasswordIssue[] = [
  'tooShort',
  'tooLong',
  'matchesIdentity',
  'common',
  'repetitive',
  'lowVariety',
]

export interface PasswordStrengthMeterProps {
  password: string
  /** Username / email: the password must not match them. */
  identity?: readonly string[]
  className?: string
}

/** Four-segment strength meter with a single actionable hint. */
export function PasswordStrengthMeter({
  password,
  identity = [],
  className,
}: PasswordStrengthMeterProps) {
  const { t } = useTranslation()
  const strength = estimatePasswordStrength(password, identity)
  const empty = password.length === 0
  const filled = empty ? 0 : Math.max(1, strength.score)
  const issue = ISSUE_ORDER.find((i) => strength.issues.includes(i))
  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <div className="flex gap-1" aria-hidden>
        {[1, 2, 3, 4].map((i) => (
          <span key={i} className="relative h-1 flex-1 overflow-hidden rounded-full bg-surface-3">
            <span
              className={cn(
                'absolute inset-0 origin-left rounded-full transition-[transform,background-color] duration-200 ease-out',
                SEGMENT_TONE[strength.score],
                i <= filled ? 'scale-x-100' : 'scale-x-0',
              )}
            />
          </span>
        ))}
      </div>
      <p className="flex min-h-4 items-baseline justify-between gap-3 text-xs" aria-live="polite">
        <span className="text-fg-subtle">
          {empty
            ? t('auth:password.policy')
            : issue
              ? t(`auth:password.issues.${issue}`)
              : t('auth:password.looksGood')}
        </span>
        {empty ? null : (
          <span className={cn('shrink-0 font-medium', LABEL_TONE[strength.score])}>
            {t(`auth:password.score.${strength.score}`)}
          </span>
        )}
      </p>
    </div>
  )
}
