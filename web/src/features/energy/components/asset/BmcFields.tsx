import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { EnergySource } from '@/api/types'
import {
  FormNumberField,
  FormSelectField,
  FormSwitchField,
  FormTextField,
} from '@/components/forms'

import {
  CIPHER_SUITES,
  IPMI_PRIVILEGES,
  passwordContext,
  SOURCE_LIMITS,
  type SourceFormValues,
} from '../../lib/sourceForm'
import { SecretField } from '../SecretField'

/** The BMC password; must be typed again when the URL / host / port changes. */
function PasswordField({ source, ipmi }: { source: EnergySource | null; ipmi: boolean }) {
  const { t } = useTranslation('energy')
  const { control } = useFormContext<SourceFormValues>()
  const [type, config] = useWatch({ control, name: ['type', 'config'] })
  return (
    <SecretField
      name="secrets.password"
      label={t('sourceForm.password')}
      ctx={passwordContext(source, { type, config })}
      required
      description={ipmi ? t('sourceForm.ipmiPasswordHint') : undefined}
      reenterHint={ipmi ? t('sourceForm.reenterHost') : t('sourceForm.reenterUrl')}
    />
  )
}

/** Redfish: HTTPS URL of the BMC, Basic credentials, TLS verification or pinning. */
export function RedfishFields({ source }: { source: EnergySource | null }) {
  const { t } = useTranslation('energy')
  const { control } = useFormContext<SourceFormValues>()
  const verify = useWatch({ control, name: 'config.verify_tls' })
  const stored = source?.type === 'redfish' && source.secret_fields_set.includes('password')
  return (
    <>
      <FormTextField<SourceFormValues>
        name="config.url"
        label={t('sourceForm.url')}
        description={
          stored
            ? `${t('sourceForm.urlHint')} ${t('sourceForm.urlRetarget')}`
            : t('sourceForm.urlHint')
        }
        required
        placeholder="https://bmc-01.example.net"
        autoComplete="off"
        spellCheck={false}
        mono
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <FormTextField<SourceFormValues>
          name="config.username"
          label={t('sourceForm.username')}
          required
          autoComplete="off"
          spellCheck={false}
          maxLength={SOURCE_LIMITS.redfishUsername}
        />
        <PasswordField source={source} ipmi={false} />
      </div>
      <div className="rounded-md border border-line-subtle bg-surface-2/40 px-3 py-2.5">
        <FormSwitchField<SourceFormValues>
          name="config.verify_tls"
          label={t('sourceForm.verifyTls')}
          description={t('sourceForm.verifyTlsHint')}
        />
      </div>
      <FormTextField<SourceFormValues>
        name="config.tls_fingerprint_sha256"
        label={t('sourceForm.fingerprint')}
        description={verify ? t('sourceForm.fingerprintHint') : t('sourceForm.fingerprintRequired')}
        required={!verify}
        placeholder="AB:CD:EF:…"
        autoComplete="off"
        spellCheck={false}
        mono
      />
      <FormTextField<SourceFormValues>
        name="config.chassis_id"
        label={t('sourceForm.chassisId')}
        description={t('sourceForm.chassisIdHint')}
        placeholder="1"
        autoComplete="off"
        spellCheck={false}
        className="sm:max-w-[calc(50%-0.5rem)]"
      />
    </>
  )
}

/** IPMI: BMC address, IPMI 2.0 credentials, cipher suite and session privilege. */
export function IpmiFields({ source }: { source: EnergySource | null }) {
  const { t } = useTranslation('energy')
  const stored = source?.type === 'ipmi' && source.secret_fields_set.includes('password')
  return (
    <>
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
        <FormTextField<SourceFormValues>
          name="config.host"
          label={t('sourceForm.host')}
          description={stored ? t('sourceForm.hostRetarget') : undefined}
          required
          placeholder="10.0.10.21"
          autoComplete="off"
          spellCheck={false}
          mono
        />
        <FormNumberField<SourceFormValues>
          name="config.port"
          label={t('sourceForm.port')}
          required
          min={1}
          max={65535}
        />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormTextField<SourceFormValues>
          name="config.username"
          label={t('sourceForm.username')}
          description={t('sourceForm.ipmiUsernameHint')}
          required
          autoComplete="off"
          spellCheck={false}
        />
        <PasswordField source={source} ipmi />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormSelectField<SourceFormValues>
          name="config.cipher_suite"
          label={t('sourceForm.cipherSuite')}
          options={CIPHER_SUITES.map((c) => ({
            value: c,
            label: t(`sourceForm.cipherSuites.${c}`),
          }))}
        />
        <FormSelectField<SourceFormValues>
          name="config.privilege"
          label={t('sourceForm.privilege')}
          description={t('sourceForm.privilegeHint')}
          options={IPMI_PRIVILEGES.map((p) => ({
            value: p,
            label: t(`sourceForm.privileges.${p}.label`),
            textValue: t(`sourceForm.privileges.${p}.label`),
            description: t(`sourceForm.privileges.${p}.description`),
          }))}
        />
      </div>
    </>
  )
}
