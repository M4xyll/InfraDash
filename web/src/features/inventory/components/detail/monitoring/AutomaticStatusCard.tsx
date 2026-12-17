import { HeartPulse } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'

/** The fields the automatic status is derived from. */
export type AutomaticStatusAsset = Pick<
  Asset,
  | 'status'
  | 'status_reason'
  | 'status_changed_at'
  | 'monitoring'
  | 'source'
  | 'discovered_state'
  | 'agent'
>

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
      <span className="text-sm text-fg-subtle">{label}</span>
      <span className="flex min-w-0 flex-wrap items-center justify-end gap-1.5 text-sm">
        {children}
      </span>
    </div>
  )
}

/**
 * What InfraDash derives on its own for this asset — agent reports and
 * discovery state — even when no monitor is attached. This is why an asset
 * without any monitor can still show as up or down.
 */
export function AutomaticStatusCard({ asset }: { asset: AutomaticStatusAsset }) {
  const { t } = useTranslation('inventory')
  const state = asset.discovered_state?.trim()
  const discovered = asset.source !== 'manual' && Boolean(state)
  return (
    <Card>
      <CardHeader
        icon={<HeartPulse />}
        title={t('monitoring.automatic')}
        description={t('monitoring.automaticDescription')}
      />
      <CardBody className="flex flex-col gap-2.5">
        <Row label={t('monitoring.statusLabel')}>
          <StatusBadge status={asset.status} />
          {asset.status_changed_at ? (
            <Trans
              t={t}
              i18nKey="header.statusSince"
              components={{ ago: <TimeAgo date={asset.status_changed_at} /> }}
            />
          ) : null}
        </Row>
        {asset.status_reason ? (
          <p className="text-xs text-fg-muted">{asset.status_reason}</p>
        ) : null}
        <Row label={t('monitoring.agentLabel')}>
          {asset.agent ? (
            <>
              <StatusBadge status={asset.agent.online ? 'online' : 'offline'} kind="agent" />
              {asset.agent.version ? (
                <span className="text-xs text-fg-faint">v{asset.agent.version}</span>
              ) : null}
            </>
          ) : (
            <span className="text-fg-muted">{t('agent.none')}</span>
          )}
        </Row>
        {discovered ? (
          <Row label={t('monitoring.discoveryLabel')}>
            <span className="text-fg-muted">
              {t('source.withState', {
                source: t(`source.${asset.source}`),
                state: t(`discoveredState.${state}`, { defaultValue: state }),
              })}
            </span>
          </Row>
        ) : null}
        {!asset.monitoring ? (
          <p className="text-xs text-fg-muted">{t('monitoring.monitoringOffNote')}</p>
        ) : null}
      </CardBody>
    </Card>
  )
}
