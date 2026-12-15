import { CircleCheck, CircleX } from 'lucide-react'
import { motion, useReducedMotion } from 'motion/react'
import type { ReactNode } from 'react'

import type { OkMessage } from '@/api/types'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { cn } from '@/lib/cn'

import { detailEntries } from '../lib/details'

export interface CheckResultProps {
  result: OkMessage
  /** Headline for success / failure ("Connection succeeded"). */
  okTitle: ReactNode
  failTitle: ReactNode
  className?: string
}

/** Outcome of a test, sync or test send: verdict, server message and details. */
export function CheckResult({ result, okTitle, failTitle, className }: CheckResultProps) {
  const reduce = useReducedMotion()
  const details = detailEntries(result.details)
  const Icon = result.ok ? CircleCheck : CircleX
  return (
    <motion.div
      role="status"
      initial={reduce ? false : { opacity: 0, y: 4 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
      className={cn(
        'flex flex-col gap-3 rounded-lg border p-3',
        result.ok ? 'border-up/30 bg-up-soft' : 'border-down/30 bg-down-soft',
        className,
      )}
    >
      <div className="flex items-start gap-2.5">
        <Icon
          className={cn('mt-0.5 size-4 shrink-0', result.ok ? 'text-up' : 'text-down')}
          aria-hidden
        />
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-sm font-semibold text-fg">{result.ok ? okTitle : failTitle}</span>
          {result.message ? (
            <span className="text-sm break-words whitespace-pre-line text-fg-muted">
              {result.message}
            </span>
          ) : null}
        </div>
      </div>
      {details.length > 0 ? (
        <KeyValueGrid
          className="rounded-md border border-line-subtle bg-surface-1/70 p-3"
          items={details.map(([label, value]) => ({
            label,
            value: value.text,
            mono: value.mono,
            wide: value.text.length > 40,
          }))}
        />
      ) : null}
    </motion.div>
  )
}
