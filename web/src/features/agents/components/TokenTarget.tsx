import { MapPin } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { EnrollmentToken } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'

/** What an enrollment token enrols: a bound asset, a new VM on a host, or a new server. */
export function TokenTarget({ token }: { token: EnrollmentToken }) {
  const { t } = useTranslation('agents')
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      {token.asset ? (
        <AssetLink asset={token.asset} />
      ) : token.asset_kind === 'vm' && token.parent_asset ? (
        <span className="flex min-w-0 items-center gap-1 text-fg-muted">
          <span className="shrink-0">{t('tokens.newVmOn')}</span>
          <AssetLink asset={token.parent_asset} status={false} />
        </span>
      ) : (
        <span className="text-fg-muted">
          {token.asset_kind === 'vm' ? t('tokens.newVm') : t('tokens.newServer')}
        </span>
      )}
      {token.location ? (
        <span className="flex items-center gap-1 text-xs text-fg-subtle">
          <MapPin className="size-3" aria-hidden />
          {token.location.name}
        </span>
      ) : null}
    </div>
  )
}
