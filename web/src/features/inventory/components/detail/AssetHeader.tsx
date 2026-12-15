import type { ReactNode } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import type { AssetDetail } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { IPAddress } from '@/components/data/IPAddress'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TagList } from '@/components/data/TagList'
import { TimeAgo } from '@/components/data/TimeAgo'
import { PageHeader } from '@/components/ui/PageHeader'

import { useAssetBreadcrumbs } from '../../hooks/useAssetBreadcrumbs'
import { KIND_LIST_PATH } from '../../lib/kinds'
import { SourceBadge } from '../shared/SourceBadge'

/** Identity, state and actions of the asset page. */
export function AssetHeader({ asset, actions }: { asset: AssetDetail; actions: ReactNode }) {
  const { t } = useTranslation('inventory')
  const navigate = useNavigate()
  const listPath = KIND_LIST_PATH[asset.kind]
  const breadcrumbs = useAssetBreadcrumbs(asset)
  return (
    <div className="flex flex-col gap-3 pb-5">
      <PageHeader
        className="pb-0"
        title={asset.name}
        breadcrumbs={breadcrumbs ?? undefined}
        leading={<AssetIcon kind={asset.kind} subtype={asset.subtype} variant="tile" size="lg" />}
        meta={
          <span className="flex flex-wrap items-center gap-2">
            <StatusBadge status={asset.status} size="md" />
            <SourceBadge source={asset.source} discoveredState={asset.discovered_state} />
          </span>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span>
              {asset.status_reason ? `${asset.status_reason} · ` : ''}
              {asset.status_changed_at ? (
                <Trans
                  t={t}
                  i18nKey="header.statusSince"
                  components={{ ago: <TimeAgo date={asset.status_changed_at} /> }}
                />
              ) : (
                t('header.noStatusChange')
              )}
            </span>
            {asset.primary_ip ? <IPAddress value={asset.primary_ip} /> : null}
          </span>
        }
        actions={actions}
      />
      {asset.tags.length > 0 ? (
        <TagList
          tags={asset.tags}
          max={10}
          onTagClick={(tag) => void navigate(`${listPath}?tag=${encodeURIComponent(tag)}`)}
          className="sm:pl-13"
        />
      ) : null}
    </div>
  )
}
