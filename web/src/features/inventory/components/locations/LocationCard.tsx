import { ArrowRight } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { Location } from '@/api/types'
import { cn } from '@/lib/cn'

import { countryName } from '../../lib/format'
import { CountryFlag } from '../shared/CountryFlag'

import { LocationIcon } from './LocationIcon'
import { LocationMenu } from './LocationMenu'

/** Location card; the name's stretched link opens the servers of the location. */
export function LocationCard({
  location,
  canWrite,
  onEdit,
  onDelete,
}: {
  location: Location
  canWrite: boolean
  onEdit: (location: Location) => void
  onDelete: (location: Location) => void
}) {
  const { t } = useTranslation('inventory')
  const place = [location.city, location.country_code ? countryName(location.country_code) : '']
    .filter(Boolean)
    .join(', ')
  return (
    <article
      className={cn(
        'group relative flex min-w-0 flex-col panel transition-[border-color,box-shadow] duration-150',
        'focus-within:border-line-strong hover:border-line-strong hover:shadow-md',
      )}
    >
      <header className="flex items-start gap-3 px-4 pt-4">
        <LocationIcon kind={location.kind} />
        <div className="min-w-0 flex-1">
          <h3 className="truncate text-md font-semibold text-fg">
            <Link
              to={`/servers?location_id=${location.id}`}
              className="rounded-xs outline-offset-2 after:absolute after:inset-0 after:content-[''] focus-visible:outline-2"
            >
              {location.name}
            </Link>
          </h3>
          <p className="truncate text-xs text-fg-subtle">
            {[t(`common:locationKind.${location.kind}`), location.provider]
              .filter(Boolean)
              .join(' · ')}
          </p>
        </div>
        {canWrite ? (
          <span className="relative z-raised -mt-1 -mr-1">
            <LocationMenu location={location} onEdit={onEdit} onDelete={onDelete} />
          </span>
        ) : null}
      </header>
      <div className="flex flex-1 flex-col gap-1.5 px-4 pt-3 pb-4 text-sm">
        <p className="flex items-center gap-2 text-fg-muted">
          <CountryFlag code={location.country_code} className="text-base leading-none" />
          <span className="truncate">{place || t('locations.noPlace')}</span>
        </p>
        {location.address ? (
          <p className="line-clamp-2 text-xs text-fg-subtle">{location.address}</p>
        ) : null}
      </div>
      <footer className="flex items-center justify-between gap-2 border-t border-line-subtle bg-surface-2/40 px-4 py-2.5 text-xs">
        <span className="numeric text-fg-muted">
          <Trans
            t={t}
            i18nKey="locations.assetCount"
            count={location.asset_count}
            components={{ n: <span className="text-md font-semibold text-fg" /> }}
          />
        </span>
        <ArrowRight
          aria-hidden
          className="size-3.5 text-fg-faint transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-fg-muted motion-reduce:transition-none"
        />
      </footer>
    </article>
  )
}
