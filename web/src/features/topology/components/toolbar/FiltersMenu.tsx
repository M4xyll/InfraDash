import { ListFilter, MapPin } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { TopologyInclude } from '@/api/types'
import { Button } from '@/components/ui/Button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'

import { useFeature } from '@/lib/hooks/useFeatures'

import { INCLUDE_KEYS } from '../../lib/constants'

/** Sentinel radio value for "all locations". */
const ALL = '__all__'

export interface LocationOption {
  id: string
  name: string
}

export interface FiltersMenuProps {
  include: Record<TopologyInclude, boolean>
  onIncludeChange: (key: TopologyInclude, value: boolean) => void
  locations: readonly LocationOption[]
  locationId: string | null
  onLocationChange: (id: string | null) => void
}

/** What the graph shows: optional layers and a single location. */
export function FiltersMenu({
  include,
  onIncludeChange,
  locations,
  locationId,
  onLocationChange,
}: FiltersMenuProps) {
  const { t } = useTranslation('topology')
  // The server drops backup targets while the backups module is off: no toggle then.
  const backups = useFeature('backups')
  const layers = backups ? INCLUDE_KEYS : INCLUDE_KEYS.filter((key) => key !== 'backups')
  const hiddenLayers = layers.filter((key) => !include[key]).length
  const active = hiddenLayers + (locationId ? 1 : 0)
  const locationName = locations.find((l) => l.id === locationId)?.name

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          size="sm"
          icon={<ListFilter />}
          aria-label={active > 0 ? t('filters.labelActive', { count: active }) : t('filters.label')}
        >
          <span className="max-sm:sr-only">{t('filters.label')}</span>
          {active > 0 ? (
            <span className="grid h-4 min-w-4 place-items-center rounded-full bg-accent px-1 numeric text-2xs font-semibold text-accent-fg">
              {active}
            </span>
          ) : null}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        <DropdownMenuLabel>{t('filters.layers')}</DropdownMenuLabel>
        {layers.map((key) => (
          <DropdownMenuCheckboxItem
            key={key}
            checked={include[key]}
            onCheckedChange={(checked) => onIncludeChange(key, checked)}
            onSelect={(event) => event.preventDefault()}
          >
            {t(`filters.include.${key}`)}
          </DropdownMenuCheckboxItem>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuSub>
          <DropdownMenuSubTrigger icon={<MapPin />}>
            <span className="flex min-w-0 flex-col">
              <span>{t('filters.location')}</span>
              <span className="truncate text-2xs text-fg-subtle">
                {locationName ?? t('filters.allLocations')}
              </span>
            </span>
          </DropdownMenuSubTrigger>
          <DropdownMenuSubContent className="max-h-80 w-60 overflow-y-auto">
            <DropdownMenuRadioGroup
              value={locationId ?? ALL}
              onValueChange={(value) => onLocationChange(value === ALL ? null : value)}
            >
              <DropdownMenuRadioItem value={ALL}>{t('filters.allLocations')}</DropdownMenuRadioItem>
              {locations.map((location) => (
                <DropdownMenuRadioItem key={location.id} value={location.id}>
                  <span className="truncate">{location.name}</span>
                </DropdownMenuRadioItem>
              ))}
            </DropdownMenuRadioGroup>
            {locations.length === 0 ? (
              <p className="px-2 py-1.5 text-xs text-fg-subtle">{t('filters.noLocations')}</p>
            ) : null}
          </DropdownMenuSubContent>
        </DropdownMenuSub>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
