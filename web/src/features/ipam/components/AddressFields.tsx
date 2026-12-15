import { Lock } from 'lucide-react'
import { useWatch, type Control } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { AssetRef } from '@/api/types'
import {
  FormAssetPickerField,
  FormSelectField,
  FormSwitchField,
  FormTextareaField,
  FormTextField,
} from '@/components/forms'
import { StatusDot } from '@/components/data/StatusDot'

import { IP_STATUSES, type AddressFormInput } from '../lib/addressSchema'

export interface AddressFieldsProps {
  control: Control<AddressFormInput>
  /** The address cannot be changed (editing, or picked on the grid). */
  addressLocked: boolean
  selectedAsset: AssetRef | null
}

/** Fields of the address form (shared by the sheet and the grid dialog). */
export function AddressFields({ control, addressLocked, selectedAsset }: AddressFieldsProps) {
  const { t } = useTranslation('ipam')
  const status = useWatch({ control, name: 'status' })
  const statusOptions = IP_STATUSES.map((s) => ({
    value: s,
    label: t(`common:status.ip.${s}`),
    textValue: t(`common:status.ip.${s}`),
    description: t(`address.statusHint.${s}`),
    icon: <StatusDot status={s} kind="ip" />,
  }))

  return (
    <>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormTextField
          name="address"
          label={t('address.address')}
          required={!addressLocked}
          readOnly={addressLocked}
          mono
          autoComplete="off"
          spellCheck={false}
          placeholder="10.0.0.10"
          suffix={addressLocked ? <Lock aria-hidden /> : undefined}
        />
        <FormSelectField
          name="status"
          label={t('address.status')}
          options={statusOptions}
          required
        />
      </div>
      <FormAssetPickerField
        name="asset_id"
        label={t('address.asset')}
        required={status === 'assigned'}
        selected={selectedAsset}
        description={status === 'assigned' ? undefined : t('address.assetOptional')}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <FormTextField
          name="interface_name"
          label={t('address.interface')}
          mono
          autoComplete="off"
          spellCheck={false}
          placeholder="eth0"
        />
        <FormTextField
          name="mac"
          label={t('address.mac')}
          mono
          autoComplete="off"
          spellCheck={false}
          placeholder="00:1a:2b:3c:4d:5e"
        />
      </div>
      <FormTextField
        name="dns_name"
        label={t('address.dnsName')}
        mono
        autoComplete="off"
        spellCheck={false}
        placeholder="web-01.example.net"
      />
      <FormSwitchField
        name="is_primary"
        label={t('address.primary')}
        description={t('address.primaryHint')}
      />
      {status === 'reserved' ? (
        <FormTextField
          name="reserved_until"
          type="datetime-local"
          label={t('address.reservedUntil')}
          description={t('address.reservedUntilHint')}
        />
      ) : null}
      <FormTextareaField name="description" label={t('address.description')} rows={2} />
    </>
  )
}
