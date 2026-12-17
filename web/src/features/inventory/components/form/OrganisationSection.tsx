import { useTranslation } from 'react-i18next'

import { FormKeyValueField } from '@/components/forms/FormKeyValueField'
import { FormSwitchField } from '@/components/forms/FormSwitchField'
import { FormTagsField } from '@/components/forms/FormTagsField'
import { FormTextareaField } from '@/components/forms/FormTextareaField'

import { useAssetTags } from '../../api'
import type { AssetFormInput } from '../../lib/assetSchema'

import { FormSection } from './FormSection'

/** Tags, custom attributes, description and maintenance mode. */
export function OrganisationSection() {
  const { t } = useTranslation('inventory')
  const tags = useAssetTags()
  const suggestions = tags.data?.map((tag) => tag.tag)
  return (
    <FormSection title={t('form.sections.organisation')}>
      <FormTagsField<AssetFormInput>
        name="tags"
        label={t('form.tags')}
        description={t('form.tagsHint')}
        suggestions={suggestions}
        className="sm:col-span-2"
      />
      <FormKeyValueField<AssetFormInput>
        name="attributes"
        label={t('form.attributes')}
        description={t('form.attributesHint')}
        maxEntries={50}
        keyPlaceholder={t('form.placeholders.attributeKey')}
        valuePlaceholder={t('form.placeholders.attributeValue')}
        className="sm:col-span-2"
      />
      <FormTextareaField<AssetFormInput>
        name="description"
        label={t('form.description')}
        rows={3}
        className="sm:col-span-2"
      />
      <FormSwitchField<AssetFormInput>
        name="maintenance"
        label={t('form.maintenance')}
        description={t('form.maintenanceHint')}
        className="sm:col-span-2"
      />
      <FormSwitchField<AssetFormInput>
        name="monitoring"
        label={t('form.monitoring')}
        description={t('form.monitoringHint')}
        className="sm:col-span-2"
      />
    </FormSection>
  )
}
