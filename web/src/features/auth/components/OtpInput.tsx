import { useEffect, useRef, type ClipboardEvent, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { otpDigits } from '../lib/otp'

export interface OtpInputProps {
  /** Current code; empty slots are spaces (read it with `otpDigits()`, lib/otp). */
  value: string
  onChange: (value: string) => void
  /** Called once all slots hold a digit. */
  onComplete?: (code: string) => void
  length?: number
  disabled?: boolean
  invalid?: boolean
  /** Focus the first box on mount. */
  focusOnMount?: boolean
  /** id of the element labelling the group. */
  labelledBy?: string
  describedBy?: string
}

function setAt(chars: string[], index: number, digit: string): string[] {
  const next = [...chars]
  next[index] = digit
  return next
}

/**
 * One-time code input: one box per digit, auto-advance, backspace goes
 * back, arrow keys move, and pasting (or OS autofill) fills every box.
 */
export function OtpInput({
  value,
  onChange,
  onComplete,
  length = 6,
  disabled,
  invalid,
  focusOnMount,
  labelledBy,
  describedBy,
}: OtpInputProps) {
  const { t } = useTranslation()
  const refs = useRef<(HTMLInputElement | null)[]>([])
  useEffect(() => {
    if (focusOnMount) refs.current[0]?.focus()
  }, [focusOnMount])

  const chars = Array.from({ length }, (_, i) =>
    /\d/.test(value[i] ?? '') ? (value[i] as string) : ' ',
  )

  const focus = (i: number) => {
    const el = refs.current[Math.max(0, Math.min(length - 1, i))]
    el?.focus()
    el?.select()
  }

  const commit = (next: string[]) => {
    const str = next.join('')
    onChange(str)
    if (next.every((c) => /\d/.test(c))) onComplete?.(str)
  }

  /** Writes `digits` starting at `from`, then focuses the next empty box. */
  const fill = (from: number, digits: string) => {
    let next = chars
    let i = from
    for (const d of digits.slice(0, length - from)) next = setAt(next, i++, d)
    commit(next)
    focus(Math.min(i, length - 1))
  }

  const onKeyDown = (i: number) => (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Backspace') {
      e.preventDefault()
      if (chars[i] !== ' ') commit(setAt(chars, i, ' '))
      else if (i > 0) {
        commit(setAt(chars, i - 1, ' '))
        focus(i - 1)
      }
    } else if (e.key === 'Delete') {
      e.preventDefault()
      commit(setAt(chars, i, ' '))
    } else if (e.key === 'ArrowLeft') {
      e.preventDefault()
      focus(i - 1)
    } else if (e.key === 'ArrowRight') {
      e.preventDefault()
      focus(i + 1)
    } else if (e.key === 'Home') {
      e.preventDefault()
      focus(0)
    } else if (e.key === 'End') {
      e.preventDefault()
      focus(length - 1)
    }
  }

  const onPaste = (i: number) => (e: ClipboardEvent<HTMLInputElement>) => {
    const digits = otpDigits(e.clipboardData.getData('text'))
    e.preventDefault()
    if (digits) fill(digits.length >= length ? 0 : i, digits)
  }

  return (
    <div
      role="group"
      aria-labelledby={labelledBy}
      aria-describedby={describedBy}
      className="flex justify-between gap-2"
    >
      {chars.map((c, i) => (
        <input
          // Positions are stable: the index is the identity of each box.
          key={i}
          ref={(el) => {
            refs.current[i] = el
          }}
          type="text"
          inputMode="numeric"
          pattern="[0-9]*"
          autoComplete={i === 0 ? 'one-time-code' : 'off'}
          disabled={disabled}
          aria-label={t('auth:otp.digit', { index: i + 1, total: length })}
          aria-invalid={invalid || undefined}
          value={c === ' ' ? '' : c}
          onFocus={(e) => e.currentTarget.select()}
          onKeyDown={onKeyDown(i)}
          onPaste={onPaste(i)}
          onChange={(e) => {
            const digits = otpDigits(e.currentTarget.value)
            if (!digits) return
            // OS autofill delivers the whole code at once.
            if (digits.length >= length) return fill(0, digits)
            // Typing into a filled box whose text was not selected: keep the new digit.
            if (digits.length === 2 && c !== ' ')
              return fill(i, digits[0] === c ? digits.slice(1) : digits.slice(0, 1))
            fill(i, digits)
          }}
          className={cn(
            'h-13 w-full min-w-0 rounded-lg border bg-surface-inset text-center font-mono numeric text-xl text-fg caret-accent',
            'transition-[border-color,box-shadow,background-color] duration-150 ease-out',
            'focus-visible:border-accent focus-visible:bg-surface-1 focus-visible:ring-3 focus-visible:ring-accent/20 focus-visible:outline-none',
            c !== ' ' ? 'border-line-strong' : 'border-line',
            invalid && 'border-down/60 focus-visible:border-down focus-visible:ring-down/20',
            'disabled:opacity-60',
          )}
        />
      ))}
    </div>
  )
}
