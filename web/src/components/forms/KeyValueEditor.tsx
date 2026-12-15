import { Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/Button'
import { IconButton } from '@/components/ui/IconButton'
import { Input } from '@/components/ui/Input'
import { cn } from '@/lib/cn'

export interface KeyValueEditorProps {
  value: Record<string, string>
  onChange: (value: Record<string, string>) => void
  onBlur?: () => void
  /** Max entries (API: attributes ≤ 50). */
  maxEntries?: number
  keyPlaceholder?: string
  valuePlaceholder?: string
  disabled?: boolean
  className?: string
  id?: string
}

interface Row {
  id: number
  key: string
  value: string
}

let rowSeq = 0
const toRows = (value: Record<string, string>): Row[] =>
  Object.entries(value).map(([key, v]) => ({ id: ++rowSeq, key, value: v }))

/** Editable list of key/value pairs (asset attributes, headers...). Empty keys are dropped. */
export function KeyValueEditor({
  value,
  onChange,
  onBlur,
  maxEntries = 50,
  keyPlaceholder,
  valuePlaceholder,
  disabled,
  className,
  id,
}: KeyValueEditorProps) {
  const { t } = useTranslation()
  const [rows, setRows] = useState<Row[]>(() => toRows(value))
  const [lastValue, setLastValue] = useState(value)

  // External reset (form.reset): rebuild rows when the object differs from what we emitted.
  if (value !== lastValue) {
    setLastValue(value)
    const emitted = toRecord(rows)
    if (JSON.stringify(emitted) !== JSON.stringify(value)) setRows(toRows(value))
  }

  const update = (next: Row[]) => {
    setRows(next)
    const record = toRecord(next)
    setLastValue(record)
    onChange(record)
  }

  return (
    <div id={id} className={cn('flex flex-col gap-1.5', className)}>
      {rows.map((row, index) => (
        <div key={row.id} className="flex items-center gap-1.5">
          <Input
            value={row.key}
            disabled={disabled}
            placeholder={keyPlaceholder ?? t('common:keyValue.key')}
            aria-label={t('common:keyValue.keyN', { n: index + 1 })}
            onChange={(e) =>
              update(rows.map((r) => (r.id === row.id ? { ...r, key: e.target.value } : r)))
            }
            onBlur={onBlur}
            mono
            className="w-2/5"
          />
          <Input
            value={row.value}
            disabled={disabled}
            placeholder={valuePlaceholder ?? t('common:keyValue.value')}
            aria-label={t('common:keyValue.valueN', { n: index + 1 })}
            onChange={(e) =>
              update(rows.map((r) => (r.id === row.id ? { ...r, value: e.target.value } : r)))
            }
            onBlur={onBlur}
          />
          <IconButton
            size="sm"
            label={t('common:keyValue.remove')}
            icon={<Trash2 />}
            disabled={disabled}
            onClick={() => update(rows.filter((r) => r.id !== row.id))}
          />
        </div>
      ))}
      <div>
        <Button
          size="sm"
          variant="ghost"
          icon={<Plus />}
          disabled={disabled || rows.length >= maxEntries}
          onClick={() => setRows([...rows, { id: ++rowSeq, key: '', value: '' }])}
        >
          {t('common:keyValue.add')}
        </Button>
      </div>
    </div>
  )
}

function toRecord(rows: readonly Row[]): Record<string, string> {
  const out: Record<string, string> = {}
  for (const r of rows) {
    const key = r.key.trim()
    if (key) out[key] = r.value
  }
  return out
}
