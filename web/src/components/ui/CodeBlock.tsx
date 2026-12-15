import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

import { CopyButton } from './CopyButton'

export interface CodeBlockProps {
  code: string
  /** Shows a "$" prompt before each line (shell commands). */
  prompt?: boolean
  /** Optional caption above the code (e.g. "Install with the premium installer"). */
  caption?: ReactNode
  /** Wrap long lines instead of scrolling horizontally (default true). */
  wrap?: boolean
  className?: string
  copyLabel?: string
}

/** Monospace, copyable block for commands and snippets. */
export function CodeBlock({
  code,
  prompt = false,
  caption,
  wrap = true,
  className,
  copyLabel,
}: CodeBlockProps) {
  const lines = code.split('\n')
  return (
    <figure
      className={cn(
        'group relative overflow-hidden rounded-lg border border-line bg-surface-inset',
        className,
      )}
    >
      {caption ? (
        <figcaption className="border-b border-line-subtle px-3 py-1.5 text-xs text-fg-subtle">
          {caption}
        </figcaption>
      ) : null}
      <div className="flex items-start">
        <pre
          className={cn(
            'min-w-0 flex-1 overflow-x-auto px-3 py-2.5 font-mono text-[0.78rem] leading-relaxed text-fg',
            // Wrap at spaces first; only split a token (URL, key) when it cannot fit at all.
            wrap ? '[overflow-wrap:anywhere] whitespace-pre-wrap' : 'whitespace-pre',
          )}
        >
          <code>
            {lines.map((line, i) => (
              <span key={i} className="flex">
                {prompt && line.trim() ? (
                  <span aria-hidden className="mr-2 shrink-0 text-fg-faint select-none">
                    $
                  </span>
                ) : null}
                {/* Separate box so wrapped continuation lines hang under the command, not the prompt. */}
                <span className="min-w-0">{line}</span>
              </span>
            ))}
          </code>
        </pre>
        <div className="shrink-0 p-1.5">
          <CopyButton value={code} label={copyLabel} />
        </div>
      </div>
    </figure>
  )
}
