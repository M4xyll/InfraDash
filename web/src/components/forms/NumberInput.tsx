import { useState } from 'react'

import { Input, type InputProps } from '@/components/ui/Input'
import { cn } from '@/lib/cn'

import { parseNumberInput } from './numberParse'

export interface NumberInputProps extends Omit<
  InputProps,
  'value' | 'onChange' | 'type' | 'defaultValue'
> {
  value: number | null | undefined
  onChange: (value: number | null) => void
  /** Allow decimals (default false: integers only). */
  decimal?: boolean
  min?: number
  max?: number
}

/**
 * Numeric text input that emits number | null (empty). Keeps the raw text
 * while typing so "1." or "-" are not lost; schema validation reports
 * out-of-range values. It fills its container unless `className` sets a
 * width (`w-24`); with a prefix or suffix the wrapper still fills it.
 */
export function NumberInput({
  value,
  onChange,
  decimal = false,
  min,
  max,
  onBlur,
  className,
  ...props
}: NumberInputProps) {
  const [text, setText] = useState(value === null || value === undefined ? '' : String(value))
  const [lastValue, setLastValue] = useState(value)
  if (value !== lastValue) {
    setLastValue(value)
    const parsed = parseNumberInput(text, decimal)
    if (parsed !== value) setText(value === null || value === undefined ? '' : String(value))
  }
  return (
    <Input
      {...props}
      type="text"
      inputMode={decimal ? 'decimal' : 'numeric'}
      value={text}
      aria-valuemin={min}
      aria-valuemax={max}
      onChange={(e) => {
        setText(e.target.value)
        const parsed = parseNumberInput(e.target.value, decimal)
        if (parsed !== 'invalid') onChange(parsed)
        else onChange(Number.NaN)
      }}
      onBlur={onBlur}
      className={cn('numeric', className)}
    />
  )
}
