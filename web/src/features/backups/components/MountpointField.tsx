import { useMemo, type ReactNode } from 'react'
import { useController, useWatch } from 'react-hook-form'
import { Trans, useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Button } from '@/components/ui/Button'
import { Field } from '@/components/ui/Field'
import { Select, type SelectOption } from '@/components/ui/Select'
import { formatBytes } from '@/lib/format'

import { useAssetFilesystems } from '../api'
import type { TargetFormInput } from '../lib/backupSchemas'
import { mountpointChoices } from '../lib/filesystems'

/**
 * Filesystem the agent measures for this target, chosen among those the
 * agent reports on the selected asset (`GET /assets/{id}`).
 */
export function MountpointField() {
  const { t } = useTranslation('backups')
  const assetId = useWatch<TargetFormInput, 'asset_id'>({ name: 'asset_id' })
  const { field, fieldState } = useController<TargetFormInput, 'mountpoint'>({
    name: 'mountpoint',
  })
  const query = useAssetFilesystems(assetId)
  const filesystems = query.data?.filesystems

  const options = useMemo<SelectOption[]>(
    () =>
      mountpointChoices(filesystems ?? [], field.value || undefined).map(({ mountpoint, fs }) => ({
        value: mountpoint,
        textValue: mountpoint,
        label: <span className="font-mono">{mountpoint}</span>,
        description: fs
          ? t('targetForm.mountpointOption', {
              device: fs.device || fs.fstype,
              fstype: fs.fstype,
              used: formatBytes(fs.used_bytes),
              total: formatBytes(fs.total_bytes),
            })
          : t('targetForm.mountpointMissing'),
      })),
    [filesystems, field.value, t],
  )

  let hint: ReactNode = t('targetForm.mountpointHint')
  let placeholder = t('targetForm.mountpointPlaceholder')
  if (!assetId) {
    placeholder = t('targetForm.mountpointNeedsAsset')
  } else if (query.isPending) {
    placeholder = t('targetForm.mountpointLoading')
  } else if (query.error) {
    hint = (
      <span className="inline-flex items-center gap-2">
        {t('targetForm.mountpointError')}
        <Button size="xs" variant="ghost" onClick={() => void query.refetch()}>
          {t('common:actions.retry')}
        </Button>
      </span>
    )
  } else if (filesystems && filesystems.length === 0) {
    hint = query.data?.agent ? (
      t('targetForm.mountpointNoneYet')
    ) : (
      <Trans
        t={t}
        i18nKey="targetForm.mountpointNoAgent"
        components={{
          agents: <Link to="/agents" className="font-medium text-accent-ink hover:underline" />,
        }}
      />
    )
  }

  return (
    <Field
      label={t('targetForm.mountpoint')}
      description={hint}
      error={fieldErrorMessage(fieldState.error)}
      required
    >
      <Select
        name={field.name}
        value={field.value ?? ''}
        onValueChange={field.onChange}
        onBlur={field.onBlur}
        options={options}
        placeholder={placeholder}
        disabled={!assetId || query.isPending || options.length === 0}
      />
    </Field>
  )
}
