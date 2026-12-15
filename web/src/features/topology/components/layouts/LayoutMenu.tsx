import { Check, ChevronDown, LayoutTemplate, Pencil, Plus, Star, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { TopologyLayout } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'

import { AUTO_LAYOUT } from '../../hooks/useLayoutManager'

export interface LayoutMenuProps {
  layouts: readonly TopologyLayout[]
  active: TopologyLayout | null
  canWrite: boolean
  autosave: boolean
  onAutosaveChange: (value: boolean) => void
  onSelect: (id: string | null) => void
  onCreate: () => void
  onRename: (layout: TopologyLayout) => void
  onSetDefault: (layout: TopologyLayout) => void
  onDelete: (layout: TopologyLayout) => void
}

/** Layout switcher and layout management (write actions need topology:write). */
export function LayoutMenu({
  layouts,
  active,
  canWrite,
  autosave,
  onAutosaveChange,
  onSelect,
  onCreate,
  onRename,
  onSetDefault,
  onDelete,
}: LayoutMenuProps) {
  const { t } = useTranslation('topology')
  const name = active?.name ?? t('layouts.automatic')
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          size="sm"
          icon={<LayoutTemplate />}
          iconEnd={<ChevronDown className="text-fg-subtle" />}
          aria-label={t('layouts.menuLabel', { name })}
          className="max-w-56"
        >
          <span className="truncate">{name}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-72">
        <DropdownMenuLabel>{t('layouts.title')}</DropdownMenuLabel>
        <DropdownMenuRadioGroup
          value={active?.id ?? AUTO_LAYOUT}
          onValueChange={(value) => onSelect(value === AUTO_LAYOUT ? null : value)}
        >
          <DropdownMenuRadioItem value={AUTO_LAYOUT}>
            <span className="flex-1 truncate">{t('layouts.automatic')}</span>
          </DropdownMenuRadioItem>
          {layouts.map((layout) => (
            <DropdownMenuRadioItem key={layout.id} value={layout.id}>
              <span className="flex-1 truncate">{layout.name}</span>
              {layout.is_default ? (
                <Badge tone="accent" size="sm" className="ml-2">
                  {t('layouts.defaultBadge')}
                </Badge>
              ) : null}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
        {canWrite ? (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem icon={<Plus />} onSelect={onCreate}>
              {t('layouts.saveAsNew')}
            </DropdownMenuItem>
            {active ? (
              <>
                <DropdownMenuItem icon={<Pencil />} onSelect={() => onRename(active)}>
                  {t('layouts.rename')}
                </DropdownMenuItem>
                <DropdownMenuItem
                  icon={active.is_default ? <Check /> : <Star />}
                  disabled={active.is_default}
                  onSelect={() => onSetDefault(active)}
                >
                  {active.is_default ? t('layouts.isDefault') : t('layouts.setDefault')}
                </DropdownMenuItem>
              </>
            ) : null}
            <DropdownMenuSeparator />
            <DropdownMenuCheckboxItem
              checked={autosave}
              onCheckedChange={(checked) => onAutosaveChange(checked)}
            >
              <span className="flex flex-col">
                <span>{t('layouts.autosave')}</span>
                <span className="text-2xs text-fg-subtle">{t('layouts.autosaveHint')}</span>
              </span>
            </DropdownMenuCheckboxItem>
            {active ? (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuItem tone="danger" icon={<Trash2 />} onSelect={() => onDelete(active)}>
                  {t('layouts.delete')}
                </DropdownMenuItem>
              </>
            ) : null}
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
