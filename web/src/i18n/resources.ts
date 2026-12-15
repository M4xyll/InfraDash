import type { Resource } from 'i18next'

export const SUPPORTED_LANGUAGES = ['en', 'fr'] as const
export type SupportedLanguage = (typeof SUPPORTED_LANGUAGES)[number]
export const FALLBACK_LANGUAGE: SupportedLanguage = 'en'

type JsonModule = { default: Record<string, unknown> } | Record<string, unknown>

const PATH_RE = /\/locales\/([a-z]{2}(?:-[A-Z]{2})?)\/([\w-]+)\.json$/

/**
 * Builds i18next resources from `locales/<lng>/<namespace>.json` modules.
 * Feature teams only drop a JSON file: the namespace is its file name.
 */
export function buildResources(modules: Record<string, JsonModule>): {
  resources: Resource
  namespaces: string[]
} {
  const resources: Resource = {}
  const namespaces = new Set<string>()
  for (const [path, mod] of Object.entries(modules)) {
    const match = PATH_RE.exec(path)
    if (!match) continue
    const [, lng = '', ns = ''] = match
    const data = (
      'default' in mod && typeof mod.default === 'object' ? mod.default : mod
    ) as Record<string, unknown>
    resources[lng] ??= {}
    resources[lng][ns] = data
    namespaces.add(ns)
  }
  return { resources, namespaces: [...namespaces].sort() }
}

/** Narrows any language tag ("fr-CA", "en-US") to a supported language. */
export function toSupportedLanguage(lng: string | null | undefined): SupportedLanguage {
  const base = (lng ?? '').toLowerCase().split('-')[0]
  return (SUPPORTED_LANGUAGES as readonly string[]).includes(base ?? '')
    ? (base as SupportedLanguage)
    : FALLBACK_LANGUAGE
}
