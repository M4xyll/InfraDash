import { z } from 'zod'

/**
 * The app's zod instance. Import `z` from '@/lib/zod', never from 'zod'
 * (ESLint enforces it): zod's JIT probes `new Function()`, which the
 * production CSP blocks (no 'unsafe-eval') and reports as a violation.
 * Jitless mode validates identically, without code generation.
 */
z.config({ jitless: true })

export { z }
