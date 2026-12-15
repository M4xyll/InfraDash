import { Wallet } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'

import { formatCost } from '../../../lib/format'

/** Monthly cost and its yearly projection. */
export function CostCard({ asset }: { asset: Pick<Asset, 'monthly_cost_cents' | 'currency'> }) {
  const { t } = useTranslation('inventory')
  const monthly = formatCost(asset.monthly_cost_cents, asset.currency)
  if (monthly === null || asset.monthly_cost_cents === null) return null
  const yearly = formatCost(asset.monthly_cost_cents * 12, asset.currency)
  return (
    <Card>
      <CardHeader icon={<Wallet />} title={t('overview.cost.title')} />
      <CardBody className="flex flex-col gap-1">
        <p className="flex items-baseline gap-1.5">
          <span className="numeric text-2xl font-display text-fg">{monthly}</span>
          <span className="text-sm text-fg-subtle">{t('overview.cost.perMonth')}</span>
        </p>
        <p className="text-xs text-fg-subtle">{t('overview.cost.perYear', { value: yearly })}</p>
      </CardBody>
    </Card>
  )
}
