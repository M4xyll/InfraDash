import { MapPinOff, Plus, PlugZap, Waypoints } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

/**
 * Nothing to draw: either no infrastructure at all (invite to add a server
 * or install an agent) or nothing in the selected location.
 */
export function TopologyEmpty({
  filtered,
  onClearFilter,
}: {
  filtered: boolean
  onClearFilter: () => void
}) {
  const { t } = useTranslation('topology')
  const canAddAsset = usePermission(PERMISSIONS.assetsWrite)
  const canEnroll = usePermission(PERMISSIONS.agentsWrite)

  return (
    <div className="relative flex size-full items-center justify-center overflow-hidden">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 bg-graticule mask-fade-radial opacity-70"
      />
      {filtered ? (
        <EmptyState
          className="relative"
          icon={<MapPinOff />}
          title={t('empty.filteredTitle')}
          description={t('empty.filteredDescription')}
          action={<Button onClick={onClearFilter}>{t('filters.allLocations')}</Button>}
        />
      ) : (
        <EmptyState
          className="relative"
          icon={<Waypoints />}
          title={t('empty.title')}
          description={t('empty.description')}
          action={
            canAddAsset ? (
              <Button variant="primary" icon={<Plus />} asChild>
                <Link to="/servers?create=1">{t('empty.addServer')}</Link>
              </Button>
            ) : null
          }
          secondaryAction={
            canEnroll ? (
              <Button icon={<PlugZap />} asChild>
                <Link to="/agents?create=1">{t('empty.installAgent')}</Link>
              </Button>
            ) : null
          }
        />
      )}
    </div>
  )
}
