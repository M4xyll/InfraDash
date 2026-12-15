import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { formatCount, type CountInput } from '../lib/bigCount'

export interface BigCountProps {
  value: CountInput
  className?: string
}

/**
 * Address count that may exceed 2^53 (IPv6 sizes arrive as decimal strings).
 * Rounded values ("2⁶⁴", "1.84 × 10¹⁹") carry the exact figure in a title.
 */
export function BigCount({ value, className }: BigCountProps) {
  const { t, i18n } = useTranslation('ipam')
  const locale = i18n.language.startsWith('fr') ? 'fr' : 'en'
  const formatted = formatCount(value, locale)
  const rounded = formatted.text !== formatted.exact && formatted.exact.length > 15
  return (
    <span
      className={cn(
        'numeric whitespace-nowrap',
        formatted.exact === '' && 'text-fg-faint',
        className,
      )}
      title={rounded ? t('usage.exact', { value: formatted.exact }) : undefined}
    >
      {formatted.text}
    </span>
  )
}
