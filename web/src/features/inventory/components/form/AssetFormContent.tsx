import { Pencil, Plus } from 'lucide-react'
import { useId, useState } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreateAsset, useUpdateAsset } from '../../api'
import {
  ASSET_ERROR_FIELD_MAP,
  assetFormSchema,
  assetToForm,
  emptyAssetForm,
  toCreateRequest,
  toUpdateRequest,
  type AssetFormValues,
} from '../../lib/assetSchema'
import { ASSET_KINDS, CHILD_KINDS, KIND_SECTION } from '../../lib/kinds'
import { SourceBadge } from '../shared/SourceBadge'

import { AccessSection } from './AccessSection'
import type { AssetFormMode } from './AssetFormSheet'
import { fieldLock, NO_LOCK } from './fieldLock'
import { HardwareSection } from './HardwareSection'
import { IdentitySection } from './IdentitySection'
import { OrganisationSection } from './OrganisationSection'
import { PlacementSection } from './PlacementSection'

/** Body of the asset sheet: form state, submit and the sticky actions. */
export function AssetFormContent({
  mode,
  onDone,
  onCancel,
}: {
  mode: AssetFormMode
  onDone: (asset: Asset | null) => void
  onCancel: () => void
}) {
  const { t } = useTranslation('inventory')
  const formId = useId()
  const create = useCreateAsset()
  const update = useUpdateAsset()
  const editing = mode.type === 'edit' ? mode.asset : null
  const parent = mode.type === 'create' ? (mode.parent ?? null) : null

  // Taken once per opening: the sheet remounts this component each time it opens.
  const [defaults] = useState(() =>
    editing
      ? assetToForm(editing)
      : emptyAssetForm(
          mode.type === 'create' ? mode.kind : 'server',
          parent ? { id: parent.id, kind: parent.kind } : null,
        ),
  )
  const form = useZodForm(assetFormSchema, { defaultValues: defaults })
  const kind = useWatch({ control: form.control, name: 'kind' })
  const section = KIND_SECTION[kind]

  // A host offers its child kinds; a list page offers every kind (it starts on its own).
  const kinds = editing ? [] : parent ? CHILD_KINDS[parent.kind] : ASSET_KINDS
  const lock = editing ? fieldLock(editing.source, t('form.discoveredHint')) : NO_LOCK

  const submit = async (values: AssetFormValues) => {
    if (!editing) {
      const created = await create.mutateAsync(toCreateRequest(values))
      notify.success(t('toast.created', { name: created.name }))
      onDone(created)
      return
    }
    const patch = toUpdateRequest(values, defaults, editing.source)
    if (Object.keys(patch).length === 0) {
      onDone(null)
      return
    }
    const saved = await update.mutateAsync({ id: editing.id, body: patch })
    notify.success(t('toast.updated', { name: saved.name }))
    onDone(saved)
  }

  return (
    <SheetContent
      size="lg"
      icon={editing ? <Pencil /> : <Plus />}
      title={editing ? t('form.editTitle', { name: editing.name }) : t(`${section}.add`)}
      description={
        editing ? (
          <span className="inline-flex flex-wrap items-center gap-2">
            {t('form.editDescription')}
            <SourceBadge source={editing.source} />
          </span>
        ) : (
          t(`form.createDescription.${kind}`)
        )
      }
      footer={
        <>
          <Button variant="ghost" onClick={onCancel}>
            {t('common:actions.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={form.formState.isSubmitting}
          >
            {editing ? t('common:actions.save') : t('common:actions.create')}
          </Button>
        </>
      }
    >
      <Form
        id={formId}
        form={form}
        onSubmit={submit}
        errorOptions={{ fieldMap: ASSET_ERROR_FIELD_MAP }}
        className="gap-7"
      >
        <FormError />
        <IdentitySection kinds={kinds} lock={lock} />
        <PlacementSection
          lock={lock}
          assetId={editing?.id}
          selectedParent={editing?.parent ?? parent}
          selectedLocation={editing?.location}
        />
        <HardwareSection lock={lock} />
        <AccessSection />
        <OrganisationSection />
      </Form>
    </SheetContent>
  )
}
