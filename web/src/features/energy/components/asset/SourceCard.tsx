import { FlaskConical, Pencil, PlugZap, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { EnergySource } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { IconButton } from '@/components/ui/IconButton'
import { LastError } from '@/features/integrations/components/LastError'

import { useTestSource } from '../../api'
import { TestResultView } from '../TestResultView'
import { SourceDetails } from './SourceDetails'

/** The server's power source: state, settings, and (with energy:write) test, edit, delete. */
export function SourceCard({
  source,
  canWrite,
  onEdit,
  onDelete,
  className,
}: {
  source: EnergySource
  canWrite: boolean
  onEdit: () => void
  onDelete: () => void
  className?: string
}) {
  const { t } = useTranslation('energy')
  const test = useTestSource(source.asset.id)
  const tested = test.data !== undefined || test.error !== null
  return (
    <Card className={className}>
      <CardHeader
        icon={<PlugZap />}
        title={t('sourceCard.title')}
        description={source.enabled ? undefined : t('sourceCard.disabledHint')}
        actions={
          canWrite ? (
            <>
              <Button
                size="sm"
                icon={<FlaskConical />}
                loading={test.isPending}
                onClick={() => test.mutate()}
              >
                {t('sourceCard.test')}
              </Button>
              <Button size="sm" icon={<Pencil />} onClick={onEdit}>
                {t('common:actions.edit')}
              </Button>
              <IconButton
                size="sm"
                icon={<Trash2 />}
                label={t('sourceCard.delete')}
                onClick={onDelete}
              />
            </>
          ) : undefined
        }
      />
      <CardBody className="flex flex-col gap-4">
        {tested ? <TestResultView result={test.data} error={test.error} /> : null}
        {source.status === 'error' && source.last_error && !tested ? (
          <LastError error={source.last_error} />
        ) : null}
        <SourceDetails source={source} />
      </CardBody>
    </Card>
  )
}
