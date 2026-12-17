import type {
  EnergySource,
  EnergySourceInput,
  EnergySourceType,
  IpmiConfig,
  IpmiPrivilege,
  ManualConfig,
  RedfishConfig,
} from '@/api/types'
import { z } from '@/lib/zod'

import { bmcUrlError, isHost, isSha256Fingerprint, normalizeBmcUrl, normalizeHost } from './network'
import {
  byteLength,
  effectiveMode,
  initialSecret,
  requiredSecretError,
  secretPayload,
  type SecretContext,
  type SecretValue,
} from './secrets'

export const SOURCE_TYPES = [
  'redfish',
  'ipmi',
  'pdu',
  'manual',
] as const satisfies readonly EnergySourceType[]
export const IPMI_PRIVILEGES = [
  'user',
  'operator',
  'administrator',
] as const satisfies readonly IpmiPrivilege[]
export const CIPHER_SUITES = ['0', '3', '17'] as const
export type CipherSuiteValue = (typeof CIPHER_SUITES)[number]

/** Server limits (internal/server/modules/energy/validate_source.go). */
export const SOURCE_LIMITS = {
  pollMin: 10,
  pollMax: 3600,
  pollDefault: 60,
  maxWatts: 100_000,
  maxOutlets: 8,
  maxOutlet: 4096,
  ipmiPort: 623,
  ipmiUsernameBytes: 16,
  ipmiPasswordBytes: 20,
  redfishUsername: 64,
  redfishPassword: 256,
} as const

export interface OutletRow {
  pdu_id: string
  outlet: number | null
}

/**
 * Values of the source sheet. The config fields of every type live side by
 * side under `config` (the username is shared by Redfish and IPMI) so that
 * 422 details such as `config.url` land on their field as they are.
 */
export interface SourceFormValues {
  type: EnergySourceType
  enabled: boolean
  poll_interval_seconds: number | null
  config: {
    url: string
    username: string
    verify_tls: boolean
    tls_fingerprint_sha256: string
    chassis_id: string
    host: string
    port: number | null
    cipher_suite: CipherSuiteValue
    privilege: IpmiPrivilege
    watts: number | null
  }
  secrets: { password: SecretValue }
  outlets: OutletRow[]
}

/** API 422 keys → form paths (secrets are edited through their `value`). */
export const SOURCE_ERROR_FIELD_MAP: Record<string, string> = {
  'secrets.password': 'secrets.password.value',
}

const isRedfish = (c: EnergySource['config']): c is RedfishConfig => 'url' in c
const isIpmi = (c: EnergySource['config']): c is IpmiConfig => 'host' in c
const isManual = (c: EnergySource['config']): c is ManualConfig => 'watts' in c

/** Form values for a new source, or for editing `source`. */
export function sourceDefaults(source: EnergySource | null): SourceFormValues {
  const c = source?.config
  const redfish = c && isRedfish(c) ? c : null
  const ipmi = c && isIpmi(c) ? c : null
  const manual = c && isManual(c) ? c : null
  return {
    type: source?.type ?? 'redfish',
    enabled: source?.enabled ?? true,
    poll_interval_seconds: source?.poll_interval_seconds ?? SOURCE_LIMITS.pollDefault,
    config: {
      url: redfish?.url ?? '',
      username: redfish?.username ?? ipmi?.username ?? '',
      verify_tls: redfish?.verify_tls ?? true,
      tls_fingerprint_sha256: redfish?.tls_fingerprint_sha256 ?? '',
      chassis_id: redfish?.chassis_id ?? '',
      host: ipmi?.host ?? '',
      port: ipmi?.port ?? SOURCE_LIMITS.ipmiPort,
      cipher_suite: String(ipmi?.cipher_suite ?? 0) as CipherSuiteValue,
      privilege: ipmi?.privilege ?? 'user',
      watts: manual?.watts ?? null,
    },
    secrets: { password: initialSecret(passwordStored(source, source?.type ?? 'redfish')) },
    outlets:
      source && source.outlets.length > 0
        ? source.outlets.map((o) => ({ pdu_id: o.pdu.id, outlet: o.outlet }))
        : [{ pdu_id: '', outlet: null }],
  }
}

/**
 * Whether the server holds a password this request would merge with: only
 * while the type is unchanged (a new type starts from no secrets).
 */
export function passwordStored(source: EnergySource | null, type: EnergySourceType): boolean {
  return source !== null && source.type === type && source.secret_fields_set.includes('password')
}

/**
 * Field that decides where the password is sent and whose edited value
 * differs from the stored one ('url' or 'host'), or null. The server then
 * requires the password again so nobody can redirect stored credentials.
 */
export function sourceRetarget(
  source: EnergySource | null,
  values: Pick<SourceFormValues, 'type' | 'config'>,
): 'url' | 'host' | null {
  if (!passwordStored(source, values.type) || !source) return null
  const c = source.config
  if (values.type === 'redfish' && isRedfish(c)) {
    return normalizeBmcUrl(values.config.url) !== normalizeBmcUrl(c.url) ? 'url' : null
  }
  if (values.type === 'ipmi' && isIpmi(c)) {
    const moved =
      normalizeHost(values.config.host) !== normalizeHost(c.host) || values.config.port !== c.port
    return moved ? 'host' : null
  }
  return null
}

/** Secrets context of the password for the values being edited. */
export function passwordContext(
  source: EnergySource | null,
  values: Pick<SourceFormValues, 'type' | 'config'>,
): SecretContext {
  return {
    stored: passwordStored(source, values.type),
    reenter: sourceRetarget(source, values) !== null,
  }
}

export interface FormIssue {
  path: (string | number)[]
  /** i18n key. */
  message: string
}

const isWhole = (n: number | null): n is number => n !== null && Number.isInteger(n)

/** Range check of a number field: i18n key of the problem, or null. */
function numberError(n: number | null, min: number, max: number, integer = true): string | null {
  if (n === null) return 'common:validation.required'
  if (Number.isNaN(n)) return 'common:validation.number'
  if (integer && !isWhole(n)) return 'common:validation.integer'
  if (n < min) return 'common:validation.tooSmall'
  if (n > max) return 'common:validation.tooLarge'
  return null
}

/** Validation of the fields that apply to the selected type (the others are ignored). */
export function sourceIssues(values: SourceFormValues, source: EnergySource | null): FormIssue[] {
  const issues: FormIssue[] = []
  const add = (path: FormIssue['path'], message: string | null) => {
    if (message) issues.push({ path, message })
  }
  const c = values.config
  add(
    ['poll_interval_seconds'],
    numberError(values.poll_interval_seconds, SOURCE_LIMITS.pollMin, SOURCE_LIMITS.pollMax),
  )

  if (values.type === 'redfish' || values.type === 'ipmi') {
    const password = values.secrets.password
    const ctx = passwordContext(source, values)
    let error = requiredSecretError(password, ctx)
    if (!error && effectiveMode(password, ctx) === 'replace') {
      // The server counts bytes for both (Go string length).
      const ipmi = values.type === 'ipmi'
      const limit = ipmi ? SOURCE_LIMITS.ipmiPasswordBytes : SOURCE_LIMITS.redfishPassword
      if (byteLength(password.value) > limit)
        error = ipmi ? 'energy:validation.ipmiPassword' : 'energy:validation.passwordTooLong'
    }
    add(['secrets', 'password', 'value'], error)
  }

  switch (values.type) {
    case 'redfish': {
      add(['config', 'url'], bmcUrlError(c.url))
      const user = c.username.trim()
      if (user === '') add(['config', 'username'], 'common:validation.required')
      else if (user.length > SOURCE_LIMITS.redfishUsername)
        add(['config', 'username'], 'common:validation.tooLong')
      const fp = c.tls_fingerprint_sha256.trim()
      if (fp !== '' && !isSha256Fingerprint(fp))
        add(['config', 'tls_fingerprint_sha256'], 'energy:validation.fingerprint')
      if (!c.verify_tls && fp === '')
        add(['config', 'tls_fingerprint_sha256'], 'energy:validation.fingerprintRequired')
      const chassis = c.chassis_id.trim()
      if (chassis !== '' && !/^[A-Za-z0-9._-]{1,128}$/.test(chassis))
        add(['config', 'chassis_id'], 'energy:validation.chassisId')
      break
    }
    case 'ipmi': {
      if (c.host.trim() === '') add(['config', 'host'], 'common:validation.required')
      else if (!isHost(c.host)) add(['config', 'host'], 'energy:validation.host')
      add(['config', 'port'], numberError(c.port, 1, 65_535))
      if (c.username === '') add(['config', 'username'], 'common:validation.required')
      else if (byteLength(c.username) > SOURCE_LIMITS.ipmiUsernameBytes)
        add(['config', 'username'], 'energy:validation.ipmiUsername')
      break
    }
    case 'manual': {
      const w = c.watts
      if (w === null) add(['config', 'watts'], 'common:validation.required')
      else if (Number.isNaN(w)) add(['config', 'watts'], 'common:validation.number')
      else if (w <= 0) add(['config', 'watts'], 'common:validation.tooSmall')
      else if (w > SOURCE_LIMITS.maxWatts) add(['config', 'watts'], 'common:validation.tooLarge')
      break
    }
    case 'pdu': {
      if (values.outlets.length === 0 || values.outlets.length > SOURCE_LIMITS.maxOutlets)
        add(['outlets'], 'energy:validation.outletCount')
      const seen = new Set<string>()
      values.outlets.forEach((o, i) => {
        if (!o.pdu_id) add(['outlets', i, 'pdu_id'], 'common:validation.required')
        const outletError = numberError(o.outlet, 1, SOURCE_LIMITS.maxOutlet)
        add(['outlets', i, 'outlet'], outletError)
        const key = `${o.pdu_id}#${o.outlet ?? ''}`
        if (o.pdu_id && !outletError && seen.has(key))
          add(['outlets', i, 'outlet'], 'energy:validation.outletTwice')
        seen.add(key)
      })
      break
    }
  }
  return issues
}

const looseNumber = z.custom<number | null>((v) => v === null || typeof v === 'number')
const secretSchema = z.object({ mode: z.enum(['keep', 'replace', 'clear']), value: z.string() })

/**
 * zod schema of the sheet. The shape only checks types (hidden fields of
 * other source types must never block a submit); the rules of the selected
 * type come from `sourceIssues`.
 */
export function buildSourceSchema(source: EnergySource | null) {
  return z
    .object({
      type: z.enum(SOURCE_TYPES),
      enabled: z.boolean(),
      poll_interval_seconds: looseNumber,
      config: z.object({
        url: z.string(),
        username: z.string(),
        verify_tls: z.boolean(),
        tls_fingerprint_sha256: z.string(),
        chassis_id: z.string(),
        host: z.string(),
        port: looseNumber,
        cipher_suite: z.enum(CIPHER_SUITES),
        privilege: z.enum(IPMI_PRIVILEGES),
        watts: looseNumber,
      }),
      secrets: z.object({ password: secretSchema }),
      outlets: z.array(z.object({ pdu_id: z.string(), outlet: looseNumber })),
    })
    .superRefine((values, ctx) => {
      for (const issue of sourceIssues(values, source)) {
        ctx.addIssue({ code: 'custom', path: issue.path, message: issue.message })
      }
    })
}

/**
 * `PUT /energy/servers/{id}` body: a full replace, so the whole config of
 * the type is sent; the password only when typed (or required again).
 */
export function toSourceRequest(
  values: SourceFormValues,
  source: EnergySource | null,
): EnergySourceInput {
  const c = values.config
  const body: EnergySourceInput = {
    type: values.type,
    enabled: values.enabled,
    poll_interval_seconds: values.poll_interval_seconds ?? SOURCE_LIMITS.pollDefault,
  }
  switch (values.type) {
    case 'redfish':
      body.config = {
        url: normalizeBmcUrl(c.url),
        username: c.username.trim(),
        verify_tls: c.verify_tls,
        tls_fingerprint_sha256: c.tls_fingerprint_sha256.trim(),
        chassis_id: c.chassis_id.trim(),
      }
      break
    case 'ipmi':
      body.config = {
        host: c.host.trim(),
        port: c.port ?? SOURCE_LIMITS.ipmiPort,
        username: c.username,
        cipher_suite: Number(c.cipher_suite) as IpmiConfig['cipher_suite'],
        privilege: c.privilege,
      }
      break
    case 'manual':
      body.config = { watts: c.watts ?? 0 }
      break
    case 'pdu':
      body.outlets = values.outlets.map((o) => ({ pdu_id: o.pdu_id, outlet: o.outlet ?? 0 }))
      break
  }
  if (values.type === 'redfish' || values.type === 'ipmi') {
    const password = secretPayload(values.secrets.password, passwordContext(source, values))
    if (password !== undefined) body.secrets = { password }
  }
  return body
}
