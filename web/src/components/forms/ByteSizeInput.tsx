import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/Input'
import { Select } from '@/components/ui/Select'
import { cn } from '@/lib/cn'

import { BYTE_UNITS, bestByteUnit, toBytes, type ByteUnit } from './byteUnits'
import { parseNumberInput } from './numberParse'

export interface ByteSizeInputProps {
  /** Value in bytes (null = empty). */
  value: number | null | undefined
  onChange: (bytes: number | null) => void
  onBlur?: () => void
  /** Units offered (default MiB, GiB, TiB). */
  units?: readonly ByteUnit[]
  id?: string
  disabled?: boolean
  placeholder?: string
  className?: string
  'aria-invalid'?: boolean
  'aria-describedby'?: string
}

/** Capacity input: a decimal number with a MiB/GiB/TiB unit, stored as bytes. */
export function ByteSizeInput({
  value,
  onChange,
  onBlur,
  units = ['MiB', 'GiB', 'TiB'],
  id,
  disabled,
  placeholder,
  className,
  ...aria
}: ByteSizeInputProps) {
  const { t } = useTranslation()
  const [unit, setUnit] = useState<ByteUnit>(() => bestByteUnit(value ?? null, units))
  const [text, setText] = useState(() => formatAmount(value, unit))
  const [lastValue, setLastValue] = useState(value)

  if (value !== lastValue) {
    setLastValue(value)
    const current = parseNumberInput(text, true)
    const currentBytes = current === null || current === 'invalid' ? null : toBytes(current, unit)
    if (currentBytes !== value) {
      const nextUnit = bestByteUnit(value ?? null, units)
      setUnit(nextUnit)
      setText(formatAmount(value, nextUnit))
    }
  }

  const emit = (nextText: string, nextUnit: ByteUnit) => {
    const parsed = parseNumberInput(nextText, true)
    if (parsed === null) onChange(null)
    else if (parsed === 'invalid') onChange(Number.NaN)
    else onChange(toBytes(parsed, nextUnit))
  }

  return (
    <div className={cn('flex w-full items-stretch', className)}>
      <Input
        id={id}
        value={text}
        disabled={disabled}
        placeholder={placeholder}
        inputMode="decimal"
        onChange={(e) => {
          setText(e.target.value)
          emit(e.target.value, unit)
        }}
        onBlur={onBlur}
        className="rounded-r-none numeric"
        {...aria}
      />
      <Select
        value={unit}
        onValueChange={(u) => {
          setUnit(u)
          emit(text, u)
        }}
        options={units.map((u) => ({ value: u, label: u }))}
        disabled={disabled}
        aria-label={t('common:units.unit')}
        className="-ml-px w-20 shrink-0 rounded-l-none"
      />
    </div>
  )
}

function formatAmount(bytes: number | null | undefined, unit: ByteUnit): string {
  if (bytes === null || bytes === undefined || !Number.isFinite(bytes)) return ''
  const amount = bytes / BYTE_UNITS[unit]
  return String(Math.round(amount * 1000) / 1000)
}
