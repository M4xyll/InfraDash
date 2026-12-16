import { describe, expect, it } from 'vitest'

import {
  assetFormSchema,
  assetToForm,
  emptyAssetForm,
  isDiscoveredField,
  sameValue,
  toCreateRequest,
  toUpdateRequest,
  type AssetFormInput,
} from './assetSchema'
import { makeAsset } from './fixtures.test-utils'

const PARENT = '00000000-0000-4000-8000-0000000000aa'

function issues(input: AssetFormInput) {
  const result = assetFormSchema.safeParse(input)
  return result.success ? [] : result.error.issues.map((i) => `${i.path.join('.')}:${i.message}`)
}

describe('assetFormSchema kind/parent rules', () => {
  it('accepts a server without parent', () => {
    expect(issues({ ...emptyAssetForm('server'), name: 'srv' })).toEqual([])
  })

  it('rejects a server with a parent', () => {
    const input = { ...emptyAssetForm('server'), name: 'srv', parent_id: PARENT }
    expect(issues(input)).toEqual(['parent_id:inventory:validation.serverNoParent'])
  })

  it('lets VMs be standalone (external VPS) but requires a parent for containers', () => {
    expect(issues({ ...emptyAssetForm('vm'), name: 'vm' })).toEqual([])
    expect(issues({ ...emptyAssetForm('container'), name: 'c' })).toEqual([
      'parent_id:inventory:validation.parentRequired.container',
    ])
  })

  it('only lets VMs run on servers', () => {
    const onVm = { ...emptyAssetForm('vm', { id: PARENT, kind: 'vm' }), name: 'vm' }
    expect(issues(onVm)).toEqual(['parent_id:inventory:validation.parentKind.vm'])
    const onServer = { ...emptyAssetForm('vm', { id: PARENT, kind: 'server' }), name: 'vm' }
    expect(issues(onServer)).toEqual([])
  })

  it('lets containers run on servers and VMs, not on containers', () => {
    for (const kind of ['server', 'vm'] as const) {
      expect(issues({ ...emptyAssetForm('container', { id: PARENT, kind }), name: 'c' })).toEqual(
        [],
      )
    }
    const onContainer = {
      ...emptyAssetForm('container', { id: PARENT, kind: 'container' }),
      name: 'c',
    }
    expect(issues(onContainer)).toEqual(['parent_id:inventory:validation.parentKind.container'])
  })

  it('leaves the parent kind check to the server when it is unknown', () => {
    const input = { ...emptyAssetForm('vm'), name: 'vm', parent_id: PARENT, parent_kind: null }
    expect(issues(input)).toEqual([])
  })

  it('validates name, URL, tags and cost', () => {
    const base = emptyAssetForm('server')
    expect(issues({ ...base, name: '   ' })).toEqual(['name:common:validation.required'])
    expect(issues({ ...base, name: 'x'.repeat(129) })).toEqual(['name:common:validation.tooLong'])
    expect(issues({ ...base, name: 'srv', management_url: 'javascript:alert(1)' })).toEqual([
      'management_url:common:validation.url',
    ])
    expect(
      issues({ ...base, name: 'srv', tags: Array.from({ length: 33 }, (_, i) => `t${i}`) }),
    ).toEqual(['tags:common:validation.tooMany'])
    expect(issues({ ...base, name: 'srv', monthly_cost: 12.5 })).toEqual([
      'currency:inventory:validation.currencyRequired',
    ])
    expect(issues({ ...base, name: 'srv', monthly_cost: -1, currency: 'EUR' })).toEqual([
      'monthly_cost:common:validation.tooSmall',
    ])
  })
})

describe('toCreateRequest', () => {
  it('sends kind-specific fields only for the matching kind', () => {
    const server = assetFormSchema.parse({
      ...emptyAssetForm('server'),
      name: ' srv ',
      location_id: 'loc',
      hypervisor: 'proxmox',
      image: 'ignored',
    })
    const body = toCreateRequest(server)
    expect(body.name).toBe('srv')
    expect(body.location_id).toBe('loc')
    expect(body.hypervisor).toBe('proxmox')
    expect(body).not.toHaveProperty('parent_id')
    expect(body).not.toHaveProperty('image')

    const container = assetFormSchema.parse({
      ...emptyAssetForm('container', { id: PARENT, kind: 'vm' }),
      name: 'nginx',
      image: 'nginx:1.27',
      location_id: 'ignored',
    })
    const cbody = toCreateRequest(container)
    expect(cbody.parent_id).toBe(PARENT)
    expect(cbody.image).toBe('nginx:1.27')
    expect(cbody).not.toHaveProperty('location_id')
    expect(cbody).not.toHaveProperty('hypervisor')
  })

  it('sends the location of a standalone VM, not of a hosted one', () => {
    const standalone = assetFormSchema.parse({
      ...emptyAssetForm('vm'),
      name: 'vps-01',
      location_id: 'loc',
    })
    const sbody = toCreateRequest(standalone)
    expect(sbody.parent_id).toBeNull()
    expect(sbody.location_id).toBe('loc')

    const hosted = assetFormSchema.parse({
      ...emptyAssetForm('vm', { id: PARENT, kind: 'server' }),
      name: 'web-01',
      location_id: 'ignored',
    })
    const hbody = toCreateRequest(hosted)
    expect(hbody.parent_id).toBe(PARENT)
    expect(hbody).not.toHaveProperty('location_id')
  })

  it('converts the cost to cents and upper-cases the currency', () => {
    const v = assetFormSchema.parse({
      ...emptyAssetForm('server'),
      name: 'srv',
      monthly_cost: 49.99,
      currency: 'eur',
    })
    const body = toCreateRequest(v)
    expect(body.monthly_cost_cents).toBe(4999)
    expect(body.currency).toBe('EUR')
  })
})

describe('toUpdateRequest', () => {
  it('sends only the changed fields', () => {
    const asset = makeAsset({ tags: ['prod'], attributes: { rack: 'B12' } })
    const initial = assetFormSchema.parse(assetToForm(asset))
    const next = { ...initial, description: 'Main hypervisor', tags: ['prod', 'paris'] }
    expect(toUpdateRequest(next, initial, 'manual')).toEqual({
      description: 'Main hypervisor',
      tags: ['prod', 'paris'],
    })
    expect(toUpdateRequest(initial, initial, 'manual')).toEqual({})
  })

  it('never sends discovery-owned fields of discovered assets', () => {
    const asset = makeAsset({ source: 'proxmox', kind: 'vm', parent_id: PARENT, hypervisor: '' })
    const initial = assetFormSchema.parse({ ...assetToForm(asset), parent_kind: 'server' })
    const next = { ...initial, cpu_cores: 2, os: 'Alpine', maintenance: true }
    expect(toUpdateRequest(next, initial, 'proxmox')).toEqual({ maintenance: true })
  })
})

describe('helpers', () => {
  it('isDiscoveredField only locks discovered assets', () => {
    expect(isDiscoveredField('manual', 'cpu_cores')).toBe(false)
    expect(isDiscoveredField('agent', 'cpu_cores')).toBe(true)
    expect(isDiscoveredField('agent', 'tags')).toBe(false)
  })

  it('assetToForm round-trips cents', () => {
    expect(assetToForm(makeAsset({ monthly_cost_cents: 12345 })).monthly_cost).toBe(123.45)
  })

  it('sameValue compares structurally', () => {
    expect(sameValue({ a: [1, { b: 2 }] }, { a: [1, { b: 2 }] })).toBe(true)
    expect(sameValue(['a'], ['a', 'b'])).toBe(false)
    expect(sameValue({ a: 1 }, { b: 1 })).toBe(false)
    expect(sameValue(null, 0)).toBe(false)
  })
})
