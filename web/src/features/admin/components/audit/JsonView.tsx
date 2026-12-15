import { useMemo } from 'react'

import { CopyButton } from '@/components/ui/CopyButton'
import { cn } from '@/lib/cn'

import { prettyJson, tokenizeJson, type JsonTokenKind } from '../../lib/jsonTokens'

const TONE: Record<JsonTokenKind, string> = {
  key: 'text-accent-ink',
  string: 'text-up',
  number: 'text-maintenance',
  boolean: 'text-degraded',
  null: 'text-fg-subtle',
  punct: 'text-fg-subtle',
}

/** Read-only, syntax-coloured JSON with a copy button. */
export function JsonView({
  value,
  label,
  className,
}: {
  value: unknown
  label: string
  className?: string
}) {
  const json = useMemo(() => prettyJson(value), [value])
  const tokens = useMemo(() => tokenizeJson(json), [json])
  return (
    <figure className={cn('relative min-w-0', className)}>
      <figcaption className="sr-only">{label}</figcaption>
      {/* Wrapped, not scrolled: the sheet body scrolls, so no keyboard trap or hidden overflow. */}
      <pre className="rounded-lg border border-line bg-surface-inset p-3 pr-10 font-mono text-xs leading-relaxed break-all whitespace-pre-wrap">
        <code>
          {tokens.map((token, i) => (
            <span key={i} className={TONE[token.kind]}>
              {token.text}
            </span>
          ))}
        </code>
      </pre>
      <CopyButton value={json} size="xs" className="absolute top-2 right-2" />
    </figure>
  )
}
