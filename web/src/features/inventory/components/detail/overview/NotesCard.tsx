import { NotebookText } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'

/** Free-form description and custom attributes. Hidden when both are empty. */
export function NotesCard({ asset }: { asset: Pick<Asset, 'description' | 'attributes'> }) {
  const { t } = useTranslation('inventory')
  const entries = Object.entries(asset.attributes).sort(([a], [b]) => a.localeCompare(b))
  const description = asset.description.trim()
  if (!description && entries.length === 0) return null
  return (
    <Card>
      <CardHeader icon={<NotebookText />} title={t('overview.notes')} />
      <CardBody className="flex flex-col gap-4">
        {description ? (
          <p className="text-sm whitespace-pre-line text-fg-muted">{description}</p>
        ) : null}
        {entries.length > 0 ? (
          <div className="flex flex-col gap-2">
            <h4 className="text-xs font-medium text-fg-subtle">{t('overview.attributes')}</h4>
            <KeyValueGrid
              columns={1}
              items={entries.map(([key, value]) => ({
                label: <span className="font-mono">{key}</span>,
                value,
                mono: true,
                copy: value || undefined,
              }))}
            />
          </div>
        ) : null}
      </CardBody>
    </Card>
  )
}
