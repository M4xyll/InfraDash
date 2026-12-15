import { useTranslation } from 'react-i18next'

import { LogoMark } from '@/components/brand/LogoMark'

/** Shown while the session is being checked. */
export function FullScreenLoader() {
  const { t } = useTranslation()
  return (
    <div role="status" aria-live="polite" className="grid min-h-dvh place-items-center bg-bg">
      <div className="flex flex-col items-center gap-4 text-fg">
        <LogoMark
          size={36}
          className="animate-[blink_1.6s_ease-in-out_infinite] motion-reduce:animate-none"
        />
        <span className="sr-only">{t('common:state.loading')}</span>
      </div>
    </div>
  )
}
