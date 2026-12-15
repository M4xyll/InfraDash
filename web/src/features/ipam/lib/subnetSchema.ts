/**
 * Subnet create/edit form: zod schema, defaults and request mapping.
 * Messages are i18n keys (translated by the form fields).
 */
import type { CreateSubnetRequest, Subnet, UpdateSubnetRequest } from '@/api/types'
import { zs } from '@/components/forms'
import { isIP } from '@/lib/ip'
import { z } from '@/lib/zod'

import { cidrContains, MIN_PREFIX, parseCidr } from './cidr'

/** Most DNS servers a subnet carries (keeps the form sane; the API has no hard limit). */
export const MAX_DNS_SERVERS = 8

export const subnetSchema = z
  .object({
    cidr: z.string().trim().min(1, 'common:validation.required'),
    name: zs.optionalString(128),
    description: zs.optionalString(2000),
    location_id: zs.nullableId(),
    routed_to_asset_id: zs.nullableId(),
    vlan_id: zs.nullableNumber({ min: 1, max: 4094, int: true }),
    gateway: z.string().trim(),
    dns_servers: z.array(z.string().trim()).max(MAX_DNS_SERVERS, 'common:validation.tooMany'),
    is_public: z.boolean(),
    tags: zs.tags(),
  })
  .superRefine((values, ctx) => {
    const info = parseCidr(values.cidr)
    if (values.cidr !== '' && !info) {
      ctx.addIssue({ code: 'custom', path: ['cidr'], message: 'common:validation.cidr' })
    } else if (info && info.prefix < MIN_PREFIX[info.version]) {
      ctx.addIssue({
        code: 'custom',
        path: ['cidr'],
        message: info.version === 4 ? 'ipam:form.errors.prefixV4' : 'ipam:form.errors.prefixV6',
      })
    }
    if (values.gateway !== '') {
      if (!isIP(values.gateway)) {
        ctx.addIssue({ code: 'custom', path: ['gateway'], message: 'common:validation.ip' })
      } else if (info && !cidrContains(info, values.gateway)) {
        ctx.addIssue({
          code: 'custom',
          path: ['gateway'],
          message: 'ipam:form.errors.gatewayOutside',
        })
      }
    }
    if (values.dns_servers.some((ip) => !isIP(ip))) {
      ctx.addIssue({ code: 'custom', path: ['dns_servers'], message: 'ipam:form.errors.dns' })
    }
  })

export type SubnetFormInput = z.input<typeof subnetSchema>
export type SubnetFormValues = z.output<typeof subnetSchema>

/** Form values for a new subnet, or for editing `subnet`. */
export function subnetDefaults(subnet?: Subnet | null): SubnetFormInput {
  return {
    cidr: subnet?.cidr ?? '',
    name: subnet?.name ?? '',
    description: subnet?.description ?? '',
    location_id: subnet?.location?.id ?? null,
    routed_to_asset_id: subnet?.routed_to?.id ?? null,
    vlan_id: subnet?.vlan_id ?? null,
    gateway: subnet?.gateway ?? '',
    dns_servers: [...(subnet?.dns_servers ?? [])],
    is_public: subnet?.is_public ?? false,
    tags: [...(subnet?.tags ?? [])],
  }
}

/** `POST /ipam/subnets` body. The CIDR is sent normalised so the preview matches what is stored. */
export function toCreateSubnetRequest(values: SubnetFormValues): CreateSubnetRequest {
  return {
    ...toUpdateSubnetRequest(values),
    cidr: parseCidr(values.cidr)?.normalized ?? values.cidr,
  }
}

/** `PATCH /ipam/subnets/{id}` body (cidr is immutable). */
export function toUpdateSubnetRequest(values: SubnetFormValues): UpdateSubnetRequest {
  return {
    name: values.name,
    description: values.description,
    location_id: values.location_id,
    routed_to_asset_id: values.routed_to_asset_id,
    vlan_id: values.vlan_id,
    gateway: values.gateway === '' ? null : values.gateway,
    dns_servers: values.dns_servers,
    is_public: values.is_public,
    tags: values.tags,
  }
}
