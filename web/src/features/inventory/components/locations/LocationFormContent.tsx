import { MapPin, Pencil } from 'lucide-react'
import { createElement, useId, useState } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { Location, LocationKind } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormSelectField } from '@/components/forms/FormSelectField'
import { FormTextareaField } from '@/components/forms/FormTextareaField'
import { FormTextField } from '@/components/forms/FormTextField'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreateLocation, useUpdateLocation } from '../../api'
import { countryFlag } from '../../lib/format'
import { LOCATION_KINDS } from '../../lib/kinds'
import {
  emptyLocationForm,
  locationFormSchema,
  locationToForm,
  toLocationPatch,
  toLocationRequest,
  type LocationFormInput,
  type LocationFormValues,
} from '../../lib/locationSchema'

import { LOCATION_ICONS } from './locationIcons'

/** Body of the location sheet (remounted at each opening). */
export function LocationFormContent({
  location,
  onDone,
}: {
  /** null = create. */
  location: Location | null
  onDone: () => void
}) {
  const { t } = useTranslation('inventory')
  const formId = useId()
  const create = useCreateLocation()
  const update = useUpdateLocation()
  const [defaults] = useState(() => (location ? locationToForm(location) : emptyLocationForm()))
  const form = useZodForm(locationFormSchema, { defaultValues: defaults })
  const country = useWatch({ control: form.control, name: 'country_code' })

  const submit = async (values: LocationFormValues) => {
    if (!location) {
      const created = await create.mutateAsync(toLocationRequest(values))
      notify.success(t('locations.toast.created', { name: created.name }))
      onDone()
      return
    }
    const initial = locationFormSchema.safeParse(defaults)
    const patch = initial.success
      ? toLocationPatch(values, initial.data)
      : toLocationRequest(values)
    if (Object.keys(patch).length > 0) {
      const saved = await update.mutateAsync({ id: location.id, body: patch })
      notify.success(t('locations.toast.updated', { name: saved.name }))
    }
    onDone()
  }

  return (
    <SheetContent
      size="md"
      icon={location ? <Pencil /> : <MapPin />}
      title={location ? t('locations.editTitle', { name: location.name }) : t('locations.add')}
      description={t('locations.formDescription')}
      footer={
        <>
          <Button variant="ghost" onClick={onDone}>
            {t('common:actions.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={form.formState.isSubmitting}
          >
            {location ? t('common:actions.save') : t('common:actions.create')}
          </Button>
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit}>
        <FormError />
        <FormTextField<LocationFormInput>
          name="name"
          label={t('locations.name')}
          required
          autoComplete="off"
          placeholder={t('locations.placeholders.name')}
        />
        <FormSelectField<LocationFormInput, LocationKind>
          name="kind"
          label={t('locations.kind')}
          required
          options={LOCATION_KINDS.map((k) => ({
            value: k,
            label: t(`common:locationKind.${k}`),
            icon: createElement(LOCATION_ICONS[k], { 'aria-hidden': true }),
          }))}
        />
        <FormTextField<LocationFormInput>
          name="provider"
          label={t('locations.provider')}
          autoComplete="organization"
          placeholder={t('locations.placeholders.provider')}
        />
        <div className="grid grid-cols-[1fr_8rem] gap-3">
          <FormTextField<LocationFormInput>
            name="city"
            label={t('locations.city')}
            autoComplete="address-level2"
          />
          <FormTextField<LocationFormInput>
            name="country_code"
            label={t('locations.country')}
            description={t('locations.countryHint')}
            autoComplete="country"
            maxLength={2}
            className="[&_input]:uppercase"
            mono
            suffix={countryFlag(country) || undefined}
            placeholder="FR"
          />
        </div>
        <FormTextareaField<LocationFormInput>
          name="address"
          label={t('locations.address')}
          rows={2}
          autoComplete="street-address"
        />
        <FormTextareaField<LocationFormInput> name="notes" label={t('locations.notes')} rows={3} />
      </Form>
    </SheetContent>
  )
}
