/**
 * IP address forms (create/edit an address, allocate the next free one):
 * zod schemas, defaults and request mapping.
 */
import type {
  AllocateAddressRequest,
  CreateAddressRequest,
  IPAddress,
  IPStatus,
  UpdateAddressRequest,
} from '@/api/types'
import { zs } from '@/components/forms'
import { isIP } from '@/lib/ip'
import { z } from '@/lib/zod'

/** Every address status, in display order. */
export const IP_STATUSES: readonly IPStatus[] = ['assigned', 'reserved', 'dhcp', 'deprecated']

const MAC_RE = /^[0-9a-f]{2}([:-])[0-9a-f]{2}(\1[0-9a-f]{2}){4}$/i
const DNS_RE = /^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)*\.?$/i

const dnsName = () =>
  zs.optionalString(253).refine((v) => v === '' || DNS_RE.test(v), 'ipam:address.errors.dnsName')

/** Rules shared by both forms: an assignment (and the primary flag) needs an asset. */
function requireAsset(
  values: { status: string; asset_id: string | null; is_primary: boolean },
  ctx: z.RefinementCtx,
) {
  if (values.status === 'assigned' && !values.asset_id) {
    ctx.addIssue({
      code: 'custom',
      path: ['asset_id'],
      message: 'ipam:address.errors.assetRequired',
    })
  }
  if (values.is_primary && !values.asset_id) {
    ctx.addIssue({
      code: 'custom',
      path: ['is_primary'],
      message: 'ipam:address.errors.primaryNeedsAsset',
    })
  }
}

export const addressSchema = z
  .object({
    address: z
      .string()
      .trim()
      .min(1, 'common:validation.required')
      .refine((v) => isIP(v), 'common:validation.ip'),
    status: z.enum(['assigned', 'reserved', 'dhcp', 'deprecated']),
    asset_id: zs.nullableId(),
    interface_name: zs.optionalString(64),
    is_primary: z.boolean(),
    dns_name: dnsName(),
    mac: zs.optionalString(32).refine((v) => v === '' || MAC_RE.test(v), 'ipam:address.errors.mac'),
    description: zs.optionalString(2000),
    /** `datetime-local` text ('' = no expiry). */
    reserved_until: z.string(),
  })
  .superRefine((values, ctx) => {
    requireAsset(values, ctx)
    if (values.reserved_until !== '' && fromLocalInput(values.reserved_until) === null) {
      ctx.addIssue({
        code: 'custom',
        path: ['reserved_until'],
        message: 'common:validation.invalid',
      })
    }
  })

export type AddressFormInput = z.input<typeof addressSchema>
export type AddressFormValues = z.output<typeof addressSchema>

/** Form values for a new address (optionally prefilled) or for editing `ip`. */
export function addressDefaults(
  ip?: IPAddress | null,
  prefill: Partial<Pick<AddressFormInput, 'address' | 'status'>> = {},
): AddressFormInput {
  return {
    address: ip?.address ?? prefill.address ?? '',
    status: ip?.status ?? prefill.status ?? 'assigned',
    asset_id: ip?.asset?.id ?? null,
    interface_name: ip?.interface_name ?? '',
    is_primary: ip?.is_primary ?? false,
    dns_name: ip?.dns_name ?? '',
    mac: ip?.mac ?? '',
    description: ip?.description ?? '',
    reserved_until: toLocalInput(ip?.reserved_until ?? null),
  }
}

/** `POST /ipam/addresses` body. */
export function toCreateAddressRequest(
  values: AddressFormValues,
  overrideOwned = false,
): CreateAddressRequest {
  return {
    address: values.address,
    status: values.status,
    asset_id: values.asset_id,
    interface_name: values.interface_name,
    is_primary: values.asset_id ? values.is_primary : false,
    dns_name: values.dns_name,
    mac: values.mac.toLowerCase(),
    description: values.description,
    // Only reservations expire: drop a stale value when the status changed.
    reserved_until: values.status === 'reserved' ? fromLocalInput(values.reserved_until) : null,
    // Only sent when the user confirmed recording a "not ours" address.
    override_owned: overrideOwned || undefined,
  }
}

/**
 * `PATCH /ipam/addresses/{id}` body (the address itself is immutable once
 * stored). Saving a discovered row converts it to manual: the API refuses
 * edits of agent/proxmox rows otherwise, since discovery would overwrite them.
 */
export function toUpdateAddressRequest(
  values: AddressFormValues,
  current: Pick<IPAddress, 'source'>,
): UpdateAddressRequest {
  const body: UpdateAddressRequest = toCreateAddressRequest(values)
  delete body.address
  if (current.source !== 'manual') body.source = 'manual'
  return body
}

export const allocateSchema = z
  .object({
    status: z.enum(['assigned', 'reserved']),
    asset_id: zs.nullableId(),
    dns_name: dnsName(),
    description: zs.optionalString(2000),
    is_primary: z.boolean(),
  })
  .superRefine(requireAsset)

export type AllocateFormInput = z.input<typeof allocateSchema>
export type AllocateFormValues = z.output<typeof allocateSchema>

/** Defaults of the "Allocate next free" dialog. */
export const ALLOCATE_DEFAULTS: AllocateFormInput = {
  status: 'assigned',
  asset_id: null,
  dns_name: '',
  description: '',
  is_primary: false,
}

/** `POST /ipam/subnets/{id}/allocate` body. */
export function toAllocateRequest(values: AllocateFormValues): AllocateAddressRequest {
  return {
    status: values.status,
    asset_id: values.asset_id,
    dns_name: values.dns_name,
    description: values.description,
    is_primary: values.asset_id ? values.is_primary : false,
  }
}

const pad = (n: number) => String(n).padStart(2, '0')

/** RFC 3339 timestamp → `datetime-local` value in the browser's zone ('' for null/invalid). */
export function toLocalInput(iso: string | null): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(
    date.getHours(),
  )}:${pad(date.getMinutes())}`
}

/** `datetime-local` value → RFC 3339 UTC ('' → null, invalid → null). */
export function fromLocalInput(value: string): string | null {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2})?$/.test(value)) return null
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? null : date.toISOString()
}
