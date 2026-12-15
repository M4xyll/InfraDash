import { z } from '@/lib/zod'

import { isCIDR, isIP } from '@/lib/ip'

import { TAG_LIMITS } from './tags'

/**
 * Reusable zod building blocks. Messages are i18n keys (namespace common),
 * translated by the form fields at render time.
 */
export const zs = {
  /** Required trimmed string. */
  requiredString: (max = 255) =>
    z.string().trim().min(1, 'common:validation.required').max(max, 'common:validation.tooLong'),
  /** Optional trimmed string ('' allowed). */
  optionalString: (max = 255) => z.string().trim().max(max, 'common:validation.tooLong'),
  email: () =>
    z.string().trim().min(1, 'common:validation.required').email('common:validation.email'),
  ip: () => z.string().trim().refine(isIP, 'common:validation.ip'),
  cidr: () => z.string().trim().refine(isCIDR, 'common:validation.cidr'),
  httpUrl: () =>
    z
      .string()
      .trim()
      .refine((v) => v === '' || /^https?:\/\/[^\s]+$/i.test(v), 'common:validation.url'),
  /** `number | null` from NumberInput/ByteSizeInput (NaN = invalid text). */
  nullableNumber: (opts: { min?: number; max?: number; int?: boolean } = {}) =>
    z
      .number({ error: 'common:validation.number' })
      .refine((n) => !Number.isNaN(n), 'common:validation.number')
      .refine((n) => !opts.int || Number.isInteger(n), 'common:validation.integer')
      .refine((n) => opts.min === undefined || n >= opts.min, 'common:validation.tooSmall')
      .refine((n) => opts.max === undefined || n <= opts.max, 'common:validation.tooLarge')
      .nullable(),
  /** Asset/location id or null. */
  nullableId: () => z.string().uuid('common:validation.invalid').nullable(),
  tags: () =>
    z
      .array(z.string().max(TAG_LIMITS.maxLength))
      .max(TAG_LIMITS.maxTags, 'common:validation.tooMany'),
  attributes: () =>
    z
      .record(z.string(), z.string())
      .refine((r) => Object.keys(r).length <= 50, 'common:validation.tooMany'),
}
