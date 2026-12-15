import { ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { TvPanel } from './TvPanel'

/** Compact all-quiet line of the anti-DDoS watch. */
export function DdosCalm({ last24h }: { last24h: number }) {
  const { t } = useTranslation('tv')
  return (
    <TvPanel className="flex-row items-center gap-[1rem] py-[1rem]">
      <span className="grid size-[2.6rem] shrink-0 place-items-center rounded-full bg-up-soft text-up">
        <ShieldCheck aria-hidden className="size-[1.4rem]" />
      </span>
      <div className="min-w-0">
        <p className="text-[1.3rem] font-semibold text-fg">{t('ddos.calm')}</p>
        <p className="text-[1rem] text-fg-subtle">{t('ddos.last24h', { count: last24h })}</p>
      </div>
    </TvPanel>
  )
}
