import { MapPin } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { AssetDetail } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'

/** Where the asset lives: location, host chain and hosted children. */
export function PlacementCard({
  asset,
  onShowChildren,
}: {
  asset: AssetDetail
  onShowChildren?: () => void
}) {
  const { t } = useTranslation('inventory')
  return (
    <Card>
      <CardHeader icon={<MapPin />} title={t('overview.placement')} />
      <CardBody>
        <KeyValueGrid
          columns={1}
          items={[
            {
              label: t('specs.location'),
              value: asset.location ? (
                <Link
                  to={`/servers?location_id=${asset.location.id}`}
                  className="underline-offset-2 hover:text-accent-ink hover:underline"
                >
                  {asset.location.name}
                </Link>
              ) : (
                t('overview.noLocation')
              ),
            },
            ...(asset.ancestors.length > 0
              ? [
                  {
                    label: t('specs.hostChain'),
                    value: (
                      <span className="flex flex-col gap-1">
                        {asset.ancestors.map((a) => (
                          <AssetLink key={a.id} asset={a} />
                        ))}
                      </span>
                    ),
                  },
                ]
              : []),
            ...(asset.kind !== 'container'
              ? [
                  {
                    label: t('specs.children'),
                    value:
                      asset.children_count > 0 && onShowChildren ? (
                        <button
                          type="button"
                          onClick={onShowChildren}
                          className="rounded-xs underline-offset-2 hover:text-accent-ink hover:underline"
                        >
                          {t('card.children', { count: asset.children_count })}
                        </button>
                      ) : (
                        t('card.children', { count: asset.children_count })
                      ),
                  },
                ]
              : []),
          ]}
        />
      </CardBody>
    </Card>
  )
}
