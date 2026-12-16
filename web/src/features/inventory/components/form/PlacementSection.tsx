import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { AssetRef, NamedRef } from '@/api/types'
import { FormLocationPickerField } from '@/components/forms/FormLocationPickerField'

import type { AssetFormInput } from '../../lib/assetSchema'

import { FormSection } from './FormSection'
import type { FieldLock } from './fieldLock'
import { ParentPickerField } from './ParentPickerField'

/** Location (servers, standalone VMs) or host (VMs with a host, containers). */
export function PlacementSection({
  lock,
  selectedParent,
  selectedLocation,
  assetId,
}: {
  lock: FieldLock
  selectedParent?: AssetRef | null
  selectedLocation?: NamedRef | null
  assetId?: string
}) {
  const { t } = useTranslation('inventory')
  const { control } = useFormContext<AssetFormInput>()
  const kind = useWatch({ control, name: 'kind' })
  const parentId = useWatch({ control, name: 'parent_id' })
  return (
    <FormSection title={t('form.sections.placement')}>
      {kind === 'server' ? (
        <FormLocationPickerField<AssetFormInput>
          name="location_id"
          label={t('form.location')}
          description={t('form.locationHint')}
          selected={selectedLocation}
          className="sm:col-span-2"
        />
      ) : (
        <>
          <ParentPickerField
            kind={kind}
            selected={selectedParent}
            excludeId={assetId}
            disabled={lock.locked('parent_id')}
            description={lock.hint('parent_id') ?? t('form.parentHint')}
          />
          {/* A standalone VM has no host to inherit the location from: it
              picks its own. Hidden as soon as a host is selected. */}
          {kind === 'vm' && !parentId && (
            <FormLocationPickerField<AssetFormInput>
              name="location_id"
              label={t('form.location')}
              description={t('form.standaloneLocationHint')}
              selected={selectedLocation}
              className="sm:col-span-2"
            />
          )}
        </>
      )}
    </FormSection>
  )
}
