import { describe, expect, it } from 'vitest'

import { buildResources, toSupportedLanguage } from './resources'

describe('buildResources', () => {
  it('registers every locales/<lng>/<ns>.json module', () => {
    const { resources, namespaces } = buildResources({
      './locales/en/common.json': { default: { hello: 'Hello' } },
      './locales/fr/common.json': { default: { hello: 'Bonjour' } },
      './locales/en/ipam.json': { title: 'IP addresses' },
      './locales/readme.md': { ignored: true },
    })
    expect(namespaces).toEqual(['common', 'ipam'])
    expect(resources.en?.common).toEqual({ hello: 'Hello' })
    expect(resources.fr?.common).toEqual({ hello: 'Bonjour' })
    expect(resources.en?.ipam).toEqual({ title: 'IP addresses' })
  })
})

describe('toSupportedLanguage', () => {
  it('narrows language tags', () => {
    expect(toSupportedLanguage('fr-CA')).toBe('fr')
    expect(toSupportedLanguage('EN-us')).toBe('en')
    expect(toSupportedLanguage('de')).toBe('en')
    expect(toSupportedLanguage(undefined)).toBe('en')
  })
})

describe('shipped locales', () => {
  const modules = import.meta.glob<Record<string, unknown>>('./locales/*/*.json', {
    eager: true,
    import: 'default',
  })
  const { resources } = buildResources(modules)

  const flatten = (value: unknown, prefix = ''): string[] =>
    value && typeof value === 'object' && !Array.isArray(value)
      ? Object.entries(value).flatMap(([k, v]) => flatten(v, prefix ? `${prefix}.${k}` : k))
      : [prefix]
  /** French has an extra "many" plural form. */
  const normalise = (keys: string[]) =>
    [...new Set(keys.map((k) => k.replace(/_(one|many|other)$/, '')))].sort()

  it('has the same keys in English and French', () => {
    const en = resources.en ?? {}
    const fr = resources.fr ?? {}
    expect(Object.keys(fr).sort()).toEqual(Object.keys(en).sort())
    for (const ns of Object.keys(en)) {
      expect(normalise(flatten(fr[ns])), `namespace ${ns}`).toEqual(normalise(flatten(en[ns])))
    }
  })
})
