import { CloudOff, TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { isConnectionError } from '@/api/errors'
import { describeError } from '@/lib/errorMessage'

/** First load failed: say so in large type; the overview keeps retrying on its own. */
export function TvError({ error }: { error: unknown }) {
  const { t } = useTranslation('tv')
  const offline = isConnectionError(error)
  const described = describeError(error, t)
  const Icon = offline ? CloudOff : TriangleAlert
  return (
    <div
      role="alert"
      className="flex flex-1 flex-col items-center justify-center gap-[1.4rem] text-center"
    >
      <Icon aria-hidden className="size-[4rem] text-fg-subtle" strokeWidth={1.5} />
      <p className="text-[2.4rem] font-display text-fg">
        {offline ? t('common:errors.connection.title') : described.title}
      </p>
      <p className="max-w-[48rem] text-[1.3rem] text-fg-subtle">{t('error.retrying')}</p>
    </div>
  )
}
