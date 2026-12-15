import { ArrowDown, ArrowUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Bitrate } from '@/components/data/Units'
import { cn } from '@/lib/cn'

export interface LiveRatesProps {
  rx: number | null | undefined
  tx: number | null | undefined
  className?: string
}

/** Inbound and outbound rates side by side, each with its direction arrow and series swatch. */
export function LiveRates({ rx, tx, className }: LiveRatesProps) {
  const { t } = useTranslation('dashboard')
  return (
    <span className={cn('inline-flex flex-wrap items-baseline gap-x-3 gap-y-0.5', className)}>
      <span className="inline-flex items-baseline gap-1" title={t('rates.in')}>
        <ArrowDown aria-hidden className="size-[0.7em] self-center text-chart-1" />
        <span className="sr-only">{t('rates.in')}</span>
        <Bitrate bps={rx} />
      </span>
      <span className="inline-flex items-baseline gap-1" title={t('rates.out')}>
        <ArrowUp aria-hidden className="size-[0.7em] self-center text-chart-2" />
        <span className="sr-only">{t('rates.out')}</span>
        <Bitrate bps={tx} />
      </span>
    </span>
  )
}
