import { Info } from 'lucide-react'
import { useWatch, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { EnergyPDU } from '@/api/types'
import { FormRadioGroupField, FormSelectField, FormTextField } from '@/components/forms'

import {
  AUTH_OPTIONS,
  PRIV_OPTIONS,
  pduSecretContext,
  pduSecretStored,
  SNMP_VERSIONS,
  type PduFormValues,
} from '../../lib/pduForm'
import { SecretField } from '../SecretField'

/** SNMP version and credentials of a PDU; secrets follow the selected version and protocols. */
export function PduSnmpFields({ pdu }: { pdu: EnergyPDU | null }) {
  const { t } = useTranslation('energy')
  const { control } = useFormContext<PduFormValues>()
  const [host, port, version, auth, priv] = useWatch({
    control,
    name: ['host', 'port', 'snmp_version', 'v3_auth_protocol', 'v3_priv_protocol'],
  })
  const target = { host, port, snmp_version: version }
  const ctx = (key: 'community' | 'auth_password' | 'priv_password') =>
    pduSecretContext(pdu, target, key)
  const storedAny = pdu !== null && pdu.secret_fields_set.length > 0 && pdu.snmp_version === version
  const switched = pdu !== null && pdu.secret_fields_set.length > 0 && pdu.snmp_version !== version
  const reenterHint = t('pduForm.reenterHint')

  return (
    <>
      <FormRadioGroupField<PduFormValues>
        name="snmp_version"
        label={t('pduForm.snmpVersion')}
        orientation="horizontal"
        options={SNMP_VERSIONS.map((v) => ({ value: v, label: t(`pduForm.versions.${v}`) }))}
      />
      {storedAny ? (
        <p className="flex items-start gap-2 rounded-md border border-line-subtle bg-surface-2/50 px-3 py-2 text-xs text-fg-subtle">
          <Info aria-hidden className="mt-px size-3.5 shrink-0" />
          {t('pduForm.retargetNote')}
        </p>
      ) : null}
      {switched ? (
        <p className="flex items-start gap-2 rounded-md border border-degraded/40 bg-degraded-soft px-3 py-2 text-xs text-fg-muted">
          <Info aria-hidden className="mt-px size-3.5 shrink-0 text-degraded" />
          {t('pduForm.versionSwitchNote')}
        </p>
      ) : null}

      {version === 'v2c' ? (
        <SecretField
          name="secrets.community"
          label={t('pduForm.community')}
          ctx={ctx('community')}
          required
          description={t('pduForm.communityHint')}
          reenterHint={reenterHint}
        />
      ) : (
        <>
          <FormTextField<PduFormValues>
            name="v3_username"
            label={t('pduForm.v3Username')}
            required
            autoComplete="off"
            spellCheck={false}
            maxLength={32}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <FormSelectField<PduFormValues>
              name="v3_auth_protocol"
              label={t('pduForm.authProtocol')}
              options={AUTH_OPTIONS.map((o) => ({ value: o, label: t(`pduForm.auth.${o}`) }))}
            />
            <FormSelectField<PduFormValues>
              name="v3_priv_protocol"
              label={t('pduForm.privProtocol')}
              description={t('pduForm.privHint')}
              options={PRIV_OPTIONS.map((o) => ({
                value: o,
                label: t(`pduForm.priv.${o}`),
                disabled: o !== 'none' && auth === 'none',
              }))}
            />
          </div>
          {auth !== 'none' ? (
            <SecretField
              name="secrets.auth_password"
              label={t('pduForm.authPassword')}
              ctx={ctx('auth_password')}
              required
              description={t('pduForm.passwordLength')}
              reenterHint={reenterHint}
            />
          ) : pduSecretStored(pdu, version, 'auth_password') ? (
            <p className="text-xs text-fg-subtle">{t('pduForm.authCleared')}</p>
          ) : null}
          {priv !== 'none' ? (
            <SecretField
              name="secrets.priv_password"
              label={t('pduForm.privPassword')}
              ctx={ctx('priv_password')}
              required
              description={t('pduForm.passwordLength')}
              reenterHint={reenterHint}
            />
          ) : pduSecretStored(pdu, version, 'priv_password') ? (
            <p className="text-xs text-fg-subtle">{t('pduForm.privCleared')}</p>
          ) : null}
        </>
      )}
    </>
  )
}
