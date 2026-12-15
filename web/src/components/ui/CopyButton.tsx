import { Check, Copy } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { useCopyToClipboard } from '@/lib/hooks/useCopyToClipboard'

import { buttonClasses, type ButtonSize, type ButtonVariant } from './buttonStyles'
import { Tooltip } from './Tooltip'

export interface CopyButtonProps {
  value: string
  /** Accessible label (default "Copy"). */
  label?: string
  /** Visible text next to the icon; icon-only when omitted. */
  children?: ReactNode
  variant?: ButtonVariant
  size?: ButtonSize
  className?: string
}

/** Copies `value` and confirms with a check mark (and a polite live region). */
export function CopyButton({
  value,
  label,
  children,
  variant = 'ghost',
  size = 'sm',
  className,
}: CopyButtonProps) {
  const { t } = useTranslation()
  const { copied, copy } = useCopyToClipboard()
  const text = label ?? t('common:actions.copy')
  const iconOnly = !children
  const button = (
    <button
      type="button"
      onClick={() => void copy(value)}
      aria-label={iconOnly ? text : undefined}
      className={cn(
        buttonClasses(variant, size),
        iconOnly && (size === 'xs' ? 'size-6 px-0' : size === 'sm' ? 'size-7 px-0' : 'size-8 px-0'),
        className,
      )}
    >
      <span className="relative grid size-4 place-items-center">
        <AnimatePresence initial={false} mode="popLayout">
          {copied ? (
            <motion.span
              key="check"
              initial={{ scale: 0.5, opacity: 0 }}
              animate={{ scale: 1, opacity: 1 }}
              exit={{ scale: 0.5, opacity: 0 }}
              transition={{ duration: 0.15 }}
              className="flex text-up"
            >
              <Check aria-hidden />
            </motion.span>
          ) : (
            <motion.span
              key="copy"
              initial={{ scale: 0.5, opacity: 0 }}
              animate={{ scale: 1, opacity: 1 }}
              exit={{ scale: 0.5, opacity: 0 }}
              transition={{ duration: 0.15 }}
              className="flex"
            >
              <Copy aria-hidden />
            </motion.span>
          )}
        </AnimatePresence>
      </span>
      {children}
      <span className="sr-only" aria-live="polite">
        {copied ? t('common:feedback.copied') : ''}
      </span>
    </button>
  )
  return iconOnly ? (
    <Tooltip content={copied ? t('common:feedback.copied') : text}>{button}</Tooltip>
  ) : (
    button
  )
}
