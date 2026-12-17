import type {
  EnergyPDU,
  EnergyPDUInput,
  PduProfile,
  SnmpAuthProtocol,
  SnmpPrivProtocol,
  SnmpVersion,
} from '@/api/types'
import { z } from '@/lib/zod'

import { isHost, normalizeHost } from './network'
import {
  effectiveMode,
  initialSecret,
  requiredSecretError,
  secretPayload,
  type SecretContext,
  type SecretValue,
} from './secrets'
import type { FormIssue } from './sourceForm'

export const PDU_PROFILES = [
  'apc',
  'raritan',
  'eaton',
  'custom',
] as const satisfies readonly PduProfile[]
export const SNMP_VERSIONS = ['v2c', 'v3'] as const satisfies readonly SnmpVersion[]

/** Select values cannot be "": "none" stands for the API's empty protocol. */
export const AUTH_OPTIONS = ['none', 'sha', 'sha256'] as const
export const PRIV_OPTIONS = ['none', 'aes'] as const
type AuthOption = (typeof AUTH_OPTIONS)[number]
type PrivOption = (typeof PRIV_OPTIONS)[number]

export type PduSecretKey = 'community' | 'auth_password' | 'priv_password'

/** Server limits (internal/server/modules/energy/validate_pdu.go). */
export const PDU_LIMITS = {
  port: 161,
  name: 128,
  v3Username: 32,
  secretMin: 8,
  secretMax: 256,
  maxMultiplier: 1_000_000,
  notes: 4096,
  oidTemplate: 256,
} as const

export const OUTLET_PLACEHOLDER = '{outlet}'

export interface PduFormValues {
  name: string
  location_id: string | null
  host: string
  port: number | null
  snmp_version: SnmpVersion
  v3_username: string
  v3_auth_protocol: AuthOption
  v3_priv_protocol: PrivOption
  profile: PduProfile
  oid_template: string
  multiplier: number | null
  notes: string
  secrets: Record<PduSecretKey, SecretValue>
}

/** API 422 keys → form paths (secrets are edited through their `value`). */
export const PDU_ERROR_FIELD_MAP: Record<string, string> = {
  'secrets.community': 'secrets.community.value',
  'secrets.auth_password': 'secrets.auth_password.value',
  'secrets.priv_password': 'secrets.priv_password.value',
}

/** Secrets of an SNMP version. */
export function secretKeysOf(version: SnmpVersion): PduSecretKey[] {
  return version === 'v2c' ? ['community'] : ['auth_password', 'priv_password']
}

/** Whether the server holds this secret for the version being edited (a version switch drops them). */
export function pduSecretStored(
  pdu: EnergyPDU | null,
  version: SnmpVersion,
  key: PduSecretKey,
): boolean {
  return pdu !== null && pdu.snmp_version === version && pdu.secret_fields_set.includes(key)
}

/** Whether a secret is used by the current settings (v3 passwords follow their protocol). */
export function secretActive(
  values: Pick<PduFormValues, 'snmp_version' | 'v3_auth_protocol' | 'v3_priv_protocol'>,
  key: PduSecretKey,
): boolean {
  if (values.snmp_version === 'v2c') return key === 'community'
  if (key === 'auth_password') return values.v3_auth_protocol !== 'none'
  if (key === 'priv_password') return values.v3_priv_protocol !== 'none'
  return false
}

/**
 * True when host or port differ from the stored PDU while it holds secrets
 * for the same version: the server then wants them typed again.
 */
export function pduRetarget(
  pdu: EnergyPDU | null,
  values: Pick<PduFormValues, 'host' | 'port' | 'snmp_version'>,
): boolean {
  if (!pdu || pdu.snmp_version !== values.snmp_version) return false
  if (!secretKeysOf(values.snmp_version).some((k) => pdu.secret_fields_set.includes(k)))
    return false
  return normalizeHost(values.host) !== normalizeHost(pdu.host) || values.port !== pdu.port
}

/** Secrets context of one key for the values being edited. */
export function pduSecretContext(
  pdu: EnergyPDU | null,
  values: Pick<PduFormValues, 'host' | 'port' | 'snmp_version'>,
  key: PduSecretKey,
): SecretContext {
  const stored = pduSecretStored(pdu, values.snmp_version, key)
  return { stored, reenter: stored && pduRetarget(pdu, values) }
}

/** Form values for a new PDU, or for editing `pdu`. */
export function pduDefaults(pdu: EnergyPDU | null): PduFormValues {
  const version = pdu?.snmp_version ?? 'v2c'
  const secret = (key: PduSecretKey) => initialSecret(pduSecretStored(pdu, version, key))
  return {
    name: pdu?.name ?? '',
    location_id: pdu?.location?.id ?? null,
    host: pdu?.host ?? '',
    port: pdu?.port ?? PDU_LIMITS.port,
    snmp_version: version,
    v3_username: pdu?.v3_username ?? '',
    v3_auth_protocol: pdu?.v3_auth_protocol || 'none',
    v3_priv_protocol: pdu?.v3_priv_protocol || 'none',
    profile: pdu?.profile ?? 'apc',
    oid_template: pdu?.oid_template ?? '',
    multiplier: pdu?.multiplier ?? 1,
    notes: pdu?.notes ?? '',
    secrets: {
      community: secret('community'),
      auth_password: secret('auth_password'),
      priv_password: secret('priv_password'),
    },
  }
}

/** i18n key of the problem with a custom OID template (server rule), or null. */
export function oidTemplateError(template: string): string | null {
  const t = template.trim().replace(/^\./, '')
  if (t === '') return 'common:validation.required'
  if (t.split(OUTLET_PLACEHOLDER).length !== 2) return 'energy:validation.oidPlaceholder'
  if (t.length > PDU_LIMITS.oidTemplate) return 'common:validation.tooLong'
  const parts = t.split('.')
  const numeric = parts.every(
    (p) => p === OUTLET_PLACEHOLDER || (/^\d{1,10}$/.test(p) && Number(p) <= 4_294_967_295),
  )
  return parts.length < 3 || !numeric ? 'energy:validation.oid' : null
}

/** Validation of the fields that apply to the selected SNMP version and profile. */
export function pduIssues(values: PduFormValues, pdu: EnergyPDU | null): FormIssue[] {
  const issues: FormIssue[] = []
  const add = (path: FormIssue['path'], message: string | null) => {
    if (message) issues.push({ path, message })
  }
  const name = values.name.trim()
  if (name === '') add(['name'], 'common:validation.required')
  else if (name.length > PDU_LIMITS.name) add(['name'], 'common:validation.tooLong')

  if (values.host.trim() === '') add(['host'], 'common:validation.required')
  else if (!isHost(values.host)) add(['host'], 'energy:validation.host')

  const port = values.port
  if (port === null) add(['port'], 'common:validation.required')
  else if (!Number.isInteger(port)) add(['port'], 'common:validation.integer')
  else if (port < 1 || port > 65_535) add(['port'], 'common:validation.invalid')

  if (values.snmp_version === 'v3') {
    const user = values.v3_username.trim()
    if (user === '') add(['v3_username'], 'common:validation.required')
    else if (user.length > PDU_LIMITS.v3Username) add(['v3_username'], 'common:validation.tooLong')
    if (values.v3_priv_protocol !== 'none' && values.v3_auth_protocol === 'none')
      add(['v3_priv_protocol'], 'energy:validation.privNeedsAuth')
  }

  for (const key of secretKeysOf(values.snmp_version)) {
    if (!secretActive(values, key)) continue
    const secret = values.secrets[key]
    const ctx = pduSecretContext(pdu, values, key)
    let error = requiredSecretError(secret, ctx)
    if (!error && effectiveMode(secret, ctx) === 'replace') {
      const length = secret.value.length
      const min = values.snmp_version === 'v3' ? PDU_LIMITS.secretMin : 1
      if (length < min) error = 'energy:validation.snmpPasswordShort'
      else if (length > PDU_LIMITS.secretMax) error = 'common:validation.tooLong'
    }
    add(['secrets', key, 'value'], error)
  }

  if (values.profile === 'custom') add(['oid_template'], oidTemplateError(values.oid_template))

  const m = values.multiplier
  if (m === null) add(['multiplier'], 'common:validation.required')
  else if (Number.isNaN(m)) add(['multiplier'], 'common:validation.number')
  else if (m <= 0) add(['multiplier'], 'common:validation.tooSmall')
  else if (m > PDU_LIMITS.maxMultiplier) add(['multiplier'], 'common:validation.tooLarge')

  if (values.notes.trim().length > PDU_LIMITS.notes) add(['notes'], 'common:validation.tooLong')
  return issues
}

const looseNumber = z.custom<number | null>((v) => v === null || typeof v === 'number')
const secretSchema = z.object({ mode: z.enum(['keep', 'replace', 'clear']), value: z.string() })

/** zod schema of the PDU sheet (shape only; the rules come from `pduIssues`). */
export function buildPduSchema(pdu: EnergyPDU | null) {
  return z
    .object({
      name: z.string(),
      location_id: z.string().nullable(),
      host: z.string(),
      port: looseNumber,
      snmp_version: z.enum(SNMP_VERSIONS),
      v3_username: z.string(),
      v3_auth_protocol: z.enum(AUTH_OPTIONS),
      v3_priv_protocol: z.enum(PRIV_OPTIONS),
      profile: z.enum(PDU_PROFILES),
      oid_template: z.string(),
      multiplier: looseNumber,
      notes: z.string(),
      secrets: z.object({
        community: secretSchema,
        auth_password: secretSchema,
        priv_password: secretSchema,
      }),
    })
    .superRefine((values, ctx) => {
      for (const issue of pduIssues(values, pdu)) {
        ctx.addIssue({ code: 'custom', path: issue.path, message: issue.message })
      }
    })
}

/**
 * Secrets of the request. A stored password whose protocol was switched off
 * is cleared ("" — the server refuses an unused one); when host or port
 * changed, every stored secret still in use goes out again.
 */
export function pduSecretsPayload(
  values: PduFormValues,
  pdu: EnergyPDU | null,
): Record<string, string> | undefined {
  const out: Record<string, string> = {}
  for (const key of secretKeysOf(values.snmp_version)) {
    const ctx = pduSecretContext(pdu, values, key)
    if (!secretActive(values, key)) {
      if (ctx.stored) out[key] = ''
      continue
    }
    const payload = secretPayload(values.secrets[key], ctx)
    if (payload !== undefined) out[key] = payload
  }
  return Object.keys(out).length > 0 ? out : undefined
}

const toAuth = (v: AuthOption): SnmpAuthProtocol => (v === 'none' ? '' : v)
const toPriv = (v: PrivOption): SnmpPrivProtocol => (v === 'none' ? '' : v)

/**
 * `POST /energy/pdus` body, also used for `PATCH` (every field is sent so
 * the PDU ends exactly as the form shows it; `location_id: null` clears it).
 */
export function toPduRequest(values: PduFormValues, pdu: EnergyPDU | null): EnergyPDUInput {
  const v3 = values.snmp_version === 'v3'
  const body: EnergyPDUInput = {
    name: values.name.trim(),
    location_id: values.location_id,
    host: values.host.trim(),
    port: values.port ?? PDU_LIMITS.port,
    snmp_version: values.snmp_version,
    v3_username: v3 ? values.v3_username.trim() : '',
    v3_auth_protocol: v3 ? toAuth(values.v3_auth_protocol) : '',
    v3_priv_protocol: v3 ? toPriv(values.v3_priv_protocol) : '',
    profile: values.profile,
    oid_template: values.profile === 'custom' ? values.oid_template.trim() : '',
    multiplier: values.multiplier ?? 1,
    notes: values.notes.trim(),
  }
  const secrets = pduSecretsPayload(values, pdu)
  if (secrets) body.secrets = secrets
  return body
}
