import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

export interface SpinnerProps {
  size?: number
  className?: string
  /** Accessible label; defaults to "Loading". Pass null when decorative. */
  label?: string | null
}

/** Thin circular activity indicator (inherits the text colour). */
export function Spinner({ size = 16, className, label }: SpinnerProps) {
  const { t } = useTranslation()
  const text = label === null ? undefined : (label ?? t('common:state.loading'))
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      fill="none"
      role={text ? 'status' : undefined}
      aria-label={text}
      aria-hidden={text ? undefined : true}
      className={cn('shrink-0 animate-spin', className)}
    >
      <circle cx="8" cy="8" r="6.25" stroke="currentColor" strokeOpacity="0.2" strokeWidth="1.5" />
      <path
        d="M14.25 8A6.25 6.25 0 0 0 8 1.75"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
      />
    </svg>
  )
}
