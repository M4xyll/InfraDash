import { useState, type Ref } from 'react'
import { useTranslation } from 'react-i18next'

import { Textarea } from '@/components/ui/Textarea'

import { parseStringList } from '../../schema/stringList'

export interface StringListInputProps {
  value: readonly string[]
  onChange: (value: string[]) => void
  onBlur?: () => void
  placeholder?: string
  disabled?: boolean
  name?: string
  ref?: Ref<HTMLTextAreaElement>
}

/**
 * One entry per line (commas also split, so pasted lists work). The raw text
 * is kept while typing so blank lines and trailing separators are not eaten;
 * the parent only sees the parsed list.
 */
export function StringListInput({
  value,
  onChange,
  onBlur,
  placeholder,
  disabled,
  name,
  ref,
}: StringListInputProps) {
  const { t } = useTranslation('integrations')
  const [text, setText] = useState(value.join('\n'))
  const [lastValue, setLastValue] = useState(value)
  // Follow external resets (form reset, defaults) without clobbering typing.
  if (value !== lastValue) {
    setLastValue(value)
    if (parseStringList(text).join('\n') !== value.join('\n')) setText(value.join('\n'))
  }
  const count = parseStringList(text).length
  return (
    <div className="flex flex-col gap-1">
      <Textarea
        ref={ref}
        name={name}
        value={text}
        rows={3}
        mono
        disabled={disabled}
        placeholder={placeholder}
        spellCheck={false}
        autoComplete="off"
        onChange={(e) => {
          setText(e.target.value)
          onChange(parseStringList(e.target.value))
        }}
        onBlur={onBlur}
      />
      <span className="self-end numeric text-2xs text-fg-faint" aria-live="polite">
        {t('form.listCount', { count })}
      </span>
    </div>
  )
}
