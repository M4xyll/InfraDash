import { ChevronRight, CircleAlert } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

export interface LastErrorProps {
  error: string
  className?: string
}

/** Last error, one line by default; expands to the full server message. */
export function LastError({ error, className }: LastErrorProps) {
  const { t } = useTranslation('integrations')
  const [open, setOpen] = useState(false)
  const panelId = useId()
  const firstLine = error.split('\n')[0] ?? error
  const expandable = error.length > 90 || error.includes('\n')
  return (
    <div
      className={cn(
        'flex flex-col gap-1 rounded-md border border-down/25 bg-down-soft px-2.5 py-1.5 text-xs',
        className,
      )}
    >
      <div className="flex items-start gap-1.5">
        <CircleAlert className="mt-px size-3.5 shrink-0 text-down" aria-hidden />
        {open ? (
          <span className="min-w-0 flex-1 font-medium text-down">{t('list.lastError')}</span>
        ) : (
          <span className="min-w-0 flex-1 truncate text-fg-muted">
            <span className="sr-only">{t('list.lastError')}: </span>
            {firstLine}
          </span>
        )}
        {expandable ? (
          <button
            type="button"
            aria-expanded={open}
            aria-controls={panelId}
            onClick={() => setOpen((o) => !o)}
            className="inline-flex shrink-0 items-center gap-0.5 rounded-xs font-medium text-fg-subtle hover:text-fg"
          >
            {open ? t('list.hideError') : t('list.showError')}
            <ChevronRight
              className={cn('size-3 transition-transform duration-150', open && 'rotate-90')}
              aria-hidden
            />
          </button>
        ) : null}
      </div>
      <AnimatePresence initial={false}>
        {open ? (
          <motion.pre
            id={panelId}
            key="details"
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
            className="overflow-hidden font-mono text-[0.72rem] leading-relaxed break-words whitespace-pre-wrap text-fg-muted"
          >
            {error}
          </motion.pre>
        ) : null}
      </AnimatePresence>
    </div>
  )
}
