import { describe, expect, it, vi } from 'vitest'

import { z } from './zod'

describe('lib/zod', () => {
  it('validates objects without generating code (CSP: no unsafe-eval)', () => {
    const FunctionSpy = vi.spyOn(globalThis, 'Function')
    const schema = z.object({ name: z.string().min(1), port: z.number().int() })
    expect(schema.safeParse({ name: 'pve-par-01', port: 8006 }).success).toBe(true)
    expect(schema.safeParse({ name: '', port: 1.5 }).success).toBe(false)
    expect(FunctionSpy).not.toHaveBeenCalled()
    FunctionSpy.mockRestore()
  })
})
