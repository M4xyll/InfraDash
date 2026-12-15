import { ChevronsDownUp, ChevronsUpDown, Network, Plus } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import type { Subnet } from '@/api/types'
import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { Toolbar, ToolbarGroup, ToolbarSpacer } from '@/components/ui/Toolbar'

import { useSubnetTreeData, type SubnetFilters } from '../api'
import { buildSubnetTree, parentIds } from '../lib/subnetTree'
import { DeleteSubnetDialog } from './DeleteSubnetDialog'
import { SubnetTreeTable } from './SubnetTreeTable'

export interface SubnetsTabProps {
  canWrite: boolean
  onCreate: () => void
  onEdit: (subnet: Subnet) => void
}

/** Subnets tab: filters in the URL, hierarchical table, delete confirmation. */
export function SubnetsTab({ canWrite, onCreate, onEdit }: SubnetsTabProps) {
  const { t } = useTranslation('ipam')
  const [params, setParams] = useSearchParams()
  const q = params.get('sq') ?? ''
  const version = params.get('sv') === '4' ? 4 : params.get('sv') === '6' ? 6 : undefined
  const publicOnly = params.get('spub') === '1'
  const filters = useMemo<SubnetFilters>(
    () => ({ q: q || undefined, version, is_public: publicOnly ? true : undefined }),
    [q, version, publicOnly],
  )
  const filtered = Boolean(q || version || publicOnly)

  const setParam = (key: string, value: string | null) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value) next.set(key, value)
        else next.delete(key)
        return next
      },
      { replace: true },
    )

  const query = useSubnetTreeData(filters)
  const roots = useMemo(
    () => (query.data ? buildSubnetTree(query.data.items) : undefined),
    [query.data],
  )
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(() => new Set())
  const onToggle = useCallback((id: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }, [])
  const parents = useMemo(() => (roots ? parentIds(roots) : new Set<string>()), [roots])

  const [deleting, setDeleting] = useState<{ open: boolean; subnet: Subnet | null }>({
    open: false,
    subnet: null,
  })
  const onDelete = useCallback((subnet: Subnet) => setDeleting({ open: true, subnet }), [])

  const empty = filtered ? (
    <EmptyState
      size="compact"
      icon={<Network />}
      title={t('subnets.empty.filtered')}
      action={
        <Button
          size="sm"
          onClick={() =>
            setParams(
              (prev) => {
                const next = new URLSearchParams(prev)
                ;['sq', 'sv', 'spub'].forEach((k) => next.delete(k))
                return next
              },
              { replace: true },
            )
          }
        >
          {t('common:filters.clearAll')}
        </Button>
      }
    />
  ) : (
    <EmptyState
      icon={<Network />}
      title={t('subnets.empty.title')}
      description={t('subnets.empty.description')}
      action={
        canWrite ? (
          <Button variant="primary" icon={<Plus />} onClick={onCreate}>
            {t('subnets.add')}
          </Button>
        ) : undefined
      }
    />
  )

  return (
    <>
      <Toolbar aria-label={t('subnets.toolbar')}>
        <ToolbarGroup>
          <SearchInput
            value={q}
            onChange={(v) => setParam('sq', v)}
            placeholder={t('subnets.search')}
            slashShortcut
          />
          <FilterChips
            label={t('subnets.versionFilter')}
            value={version ? (String(version) as '4' | '6') : null}
            onChange={(v) => setParam('sv', v)}
            options={[
              { value: '4', label: 'IPv4' },
              { value: '6', label: 'IPv6' },
            ]}
          />
          <FilterChips
            label={t('subnets.publicFilter')}
            allLabel={false}
            value={publicOnly ? 'public' : null}
            onChange={(v) => setParam('spub', v ? '1' : null)}
            options={[{ value: 'public', label: t('subnets.publicOnly') }]}
          />
        </ToolbarGroup>
        <ToolbarSpacer />
        {parents.size > 0 ? (
          <ToolbarGroup>
            <Button
              size="sm"
              variant="ghost"
              icon={<ChevronsUpDown />}
              onClick={() => setCollapsed(new Set())}
              disabled={collapsed.size === 0}
            >
              {t('subnets.expandAll')}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              icon={<ChevronsDownUp />}
              onClick={() => setCollapsed(new Set(parents))}
            >
              {t('subnets.collapseAll')}
            </Button>
          </ToolbarGroup>
        ) : null}
      </Toolbar>
      <SubnetTreeTable
        roots={roots}
        collapsed={collapsed}
        onToggle={onToggle}
        loading={query.isFetching}
        error={query.error}
        onRetry={() => void query.refetch()}
        canWrite={canWrite}
        onEdit={onEdit}
        onDelete={onDelete}
        empty={empty}
      />
      <DeleteSubnetDialog
        subnet={deleting.subnet}
        open={deleting.open}
        onOpenChange={(open) => setDeleting((d) => ({ ...d, open }))}
      />
    </>
  )
}
