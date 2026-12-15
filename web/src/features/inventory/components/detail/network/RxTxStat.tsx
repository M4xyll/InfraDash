import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

/** One statistic of a traffic summary, inbound over outbound (inside a <dl>). */
export function RxTxStat({ label, rx, tx }: { label: string; rx: ReactNode; tx: ReactNode }) {
  const { t } = useTranslation('inventory')
  return (
    <div className="flex flex-col gap-1">
      <dt className="text-xs text-fg-subtle">{label}</dt>
      <dd className="flex flex-col gap-0.5 text-xs">
        <span className="flex items-center justify-between gap-2">
          <span className="text-fg-subtle">{t('network.in')}</span>
          <span className="text-fg">{rx}</span>
        </span>
        <span className="flex items-center justify-between gap-2">
          <span className="text-fg-subtle">{t('network.out')}</span>
          <span className="text-fg">{tx}</span>
        </span>
      </dd>
    </div>
  )
}
