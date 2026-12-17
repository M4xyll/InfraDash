import type { Asset, AssetKind, CreateAssetRequest, UpdateAssetRequest } from '@/api/types'
import { zs } from '@/components/forms/schemas'
import { z } from '@/lib/zod'

import { PARENT_KINDS } from './kinds'

const KIND = z.enum(['server', 'vm', 'container'])

/** Largest monthly cost accepted (monthly_cost_cents is a Postgres integer). */
const MAX_COST = 21_474_836.47

/**
 * Asset create/edit form. Mirrors the server rules of docs/api.md §3:
 * server ⇒ no parent; vm ⇒ parent is a server, or no parent (external VPS);
 * container ⇒ parent is a server or a VM (required); name 1–128; tags ≤ 32;
 * attributes ≤ 50; http(s) URL.
 * `parent_kind` is UI state (kind of the picked parent), never sent.
 * `monthly_cost` is entered in currency units and sent as cents.
 */
export const assetFormSchema = z
  .object({
    kind: KIND,
    name: zs.requiredString(128),
    hostname: zs.optionalString(253),
    subtype: zs.optionalString(32),
    parent_id: z.string().nullable(),
    parent_kind: KIND.nullable(),
    location_id: z.string().nullable(),
    provider: zs.optionalString(128),
    os: zs.optionalString(128),
    cpu_model: zs.optionalString(255),
    cpu_cores: zs.nullableNumber({ min: 0, max: 1_000_000, int: true }),
    memory_bytes: zs.nullableNumber({ min: 0 }),
    disk_bytes: zs.nullableNumber({ min: 0 }),
    bandwidth_capacity_mbps: zs.nullableNumber({ min: 0, max: 2_147_483_647, int: true }),
    hypervisor: zs.optionalString(32),
    image: zs.optionalString(512),
    tags: zs.tags(),
    attributes: zs.attributes(),
    management_url: zs.httpUrl().max(2048, 'common:validation.tooLong'),
    monthly_cost: zs.nullableNumber({ min: 0, max: MAX_COST }),
    currency: z.string(),
    description: zs.optionalString(4000),
    maintenance: z.boolean(),
    monitoring: z.boolean(),
  })
  .superRefine((v, ctx) => {
    if (v.kind === 'server') {
      if (v.parent_id) {
        ctx.addIssue({
          code: 'custom',
          path: ['parent_id'],
          message: 'inventory:validation.serverNoParent',
        })
      }
    } else if (v.kind === 'container' && !v.parent_id) {
      ctx.addIssue({
        code: 'custom',
        path: ['parent_id'],
        message: 'inventory:validation.parentRequired.container',
      })
    } else if (v.parent_id && v.parent_kind && !PARENT_KINDS[v.kind].includes(v.parent_kind)) {
      ctx.addIssue({
        code: 'custom',
        path: ['parent_id'],
        message: `inventory:validation.parentKind.${v.kind}`,
      })
    }
    if (v.monthly_cost !== null && !v.currency) {
      ctx.addIssue({
        code: 'custom',
        path: ['currency'],
        message: 'inventory:validation.currencyRequired',
      })
    }
  })

export type AssetFormInput = z.input<typeof assetFormSchema>
export type AssetFormValues = z.output<typeof assetFormSchema>

/** 422 detail keys that differ from form field names. */
export const ASSET_ERROR_FIELD_MAP: Record<string, string> = {
  monthly_cost_cents: 'monthly_cost',
  // `kind` has no visible field: route it to the form's root error.
  kind: '__root__',
}

/**
 * Fields the agent or the Proxmox sync owns on discovered assets
 * (docs/agent-protocol.md §6, architecture.md §6): shown read-only in the
 * edit form and never sent.
 */
export const DISCOVERED_FIELDS = [
  'subtype',
  'parent_id',
  'hostname',
  'os',
  'cpu_model',
  'cpu_cores',
  'memory_bytes',
  'disk_bytes',
  'hypervisor',
  'image',
] as const satisfies readonly (keyof AssetFormValues)[]

export type DiscoveredField = (typeof DISCOVERED_FIELDS)[number]

/** True when `field` is owned by discovery for this source. */
export function isDiscoveredField(source: Asset['source'] | undefined, field: string): boolean {
  return (
    source !== undefined &&
    source !== 'manual' &&
    (DISCOVERED_FIELDS as readonly string[]).includes(field)
  )
}

/** Blank form for a new asset of `kind`, optionally under a parent. */
export function emptyAssetForm(
  kind: AssetKind,
  parent?: { id: string; kind: AssetKind } | null,
): AssetFormInput {
  return {
    kind,
    name: '',
    hostname: '',
    subtype: '',
    parent_id: parent?.id ?? null,
    parent_kind: parent?.kind ?? null,
    location_id: null,
    provider: '',
    os: '',
    cpu_model: '',
    cpu_cores: null,
    memory_bytes: null,
    disk_bytes: null,
    bandwidth_capacity_mbps: null,
    hypervisor: '',
    image: '',
    tags: [],
    attributes: {},
    management_url: '',
    monthly_cost: null,
    currency: '',
    description: '',
    maintenance: false,
    monitoring: true,
  }
}

/** Form values of an existing asset (edit). */
export function assetToForm(asset: Asset): AssetFormInput {
  return {
    kind: asset.kind,
    name: asset.name,
    hostname: asset.hostname,
    subtype: asset.subtype,
    parent_id: asset.parent_id,
    parent_kind: asset.parent?.kind ?? null,
    location_id: asset.location_id,
    provider: asset.provider,
    os: asset.os,
    cpu_model: asset.cpu_model,
    cpu_cores: asset.cpu_cores,
    memory_bytes: asset.memory_bytes,
    disk_bytes: asset.disk_bytes,
    bandwidth_capacity_mbps: asset.bandwidth_capacity_mbps,
    hypervisor: asset.hypervisor,
    image: asset.image,
    tags: [...asset.tags],
    attributes: { ...asset.attributes },
    management_url: asset.management_url,
    monthly_cost: asset.monthly_cost_cents === null ? null : asset.monthly_cost_cents / 100,
    currency: asset.currency,
    description: asset.description,
    maintenance: asset.maintenance,
    monitoring: asset.monitoring,
  }
}

/** Builds the POST /assets body. Kind-specific fields are dropped for other kinds. */
export function toCreateRequest(v: AssetFormValues): CreateAssetRequest {
  const body: CreateAssetRequest = {
    kind: v.kind,
    name: v.name,
    hostname: v.hostname,
    subtype: v.subtype,
    provider: v.provider,
    os: v.os,
    cpu_model: v.cpu_model,
    cpu_cores: v.cpu_cores,
    memory_bytes: v.memory_bytes,
    disk_bytes: v.disk_bytes,
    bandwidth_capacity_mbps: v.bandwidth_capacity_mbps,
    tags: v.tags,
    attributes: v.attributes,
    management_url: v.management_url,
    monthly_cost_cents: v.monthly_cost === null ? null : Math.round(v.monthly_cost * 100),
    currency: v.monthly_cost === null ? v.currency : v.currency.toUpperCase(),
    description: v.description,
    maintenance: v.maintenance,
    monitoring: v.monitoring,
  }
  if (v.kind === 'server') {
    body.location_id = v.location_id
    body.hypervisor = v.hypervisor
  } else {
    body.parent_id = v.parent_id
    // A standalone VM (no host, external VPS) owns its location; with a
    // host the location is inherited and the server rejects an explicit one.
    if (v.kind === 'vm' && !v.parent_id) body.location_id = v.location_id
  }
  if (v.kind === 'container') body.image = v.image
  return body
}

/**
 * PATCH body: only the fields that changed since `initial`, without
 * discovery-owned fields on discovered assets (`kind` is immutable).
 */
export function toUpdateRequest(
  v: AssetFormValues,
  initial: AssetFormValues,
  source: Asset['source'],
): UpdateAssetRequest {
  const next = toCreateRequest(v)
  const prev = toCreateRequest(initial)
  const patch: UpdateAssetRequest = {}
  for (const key of Object.keys(next) as (keyof CreateAssetRequest)[]) {
    if (key === 'kind' || isDiscoveredField(source, key)) continue
    if (!sameValue(next[key], prev[key])) Object.assign(patch, { [key]: next[key] })
  }
  return patch
}

/** Structural equality for JSON-like values (arrays, plain objects, primitives). */
export function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true
  if (Array.isArray(a) && Array.isArray(b)) {
    return a.length === b.length && a.every((x, i) => sameValue(x, b[i]))
  }
  if (a && b && typeof a === 'object' && typeof b === 'object') {
    const ka = Object.keys(a)
    const kb = Object.keys(b)
    return (
      ka.length === kb.length &&
      ka.every((k) =>
        sameValue((a as Record<string, unknown>)[k], (b as Record<string, unknown>)[k]),
      )
    )
  }
  return false
}
