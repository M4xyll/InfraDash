import { Plus, RadioTower } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Agent, AgentListParams } from '@/api/types'
import { useListParams } from '@/components/data/useListParams'
import { useRegisterCommands } from '@/components/layout'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { PageHeader } from '@/components/ui/PageHeader'
import { Sheet } from '@/components/ui/Sheet'
import { useCreateParam } from '@/features/integrations/hooks/useCreateParam'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useAgents, useAgentsRealtime } from '../api'
import { AgentDangerDialogs, type DangerAction } from '../components/AgentDangerDialogs'
import { AgentFilters } from '../components/AgentFilters'
import { AgentSheetBody } from '../components/AgentSheet'
import { AgentsTable } from '../components/AgentsTable'
import { EnrollmentTokens } from '../components/EnrollmentTokens'
import { AddAgentWizard } from '../components/wizard/AddAgentWizard'
import { connectionParams, parseConnection } from '../lib/agentState'

/** `/agents`: connected agents, enrollment tokens and the "Add an agent" wizard. */
export function AgentsPage() {
  const { t } = useTranslation('agents')
  const canWrite = usePermission(PERMISSIONS.agentsWrite)
  const list = useListParams({ filters: ['state'] })
  const connection = parseConnection(list.filters.state)
  const params = useMemo<AgentListParams>(
    () => ({
      q: list.q || undefined,
      limit: list.limit,
      offset: list.offset,
      ...connectionParams(connection),
    }),
    [list.q, list.limit, list.offset, connection],
  )
  const agents = useAgents(params)
  useAgentsRealtime()

  const [wizardOpen, setWizardOpen] = useCreateParam()
  // `session` remounts the form on every opening (fresh defaults after a save).
  const [editing, setEditing] = useState<{ agent: Agent; session: number } | null>(null)
  const [sheetOpen, setSheetOpen] = useState(false)
  const [danger, setDanger] = useState<DangerAction | null>(null)

  const openWizard = useCallback(() => setWizardOpen(true), [setWizardOpen])
  const onEdit = useCallback((agent: Agent) => {
    setEditing((prev) => ({ agent, session: (prev?.session ?? 0) + 1 }))
    setSheetOpen(true)
  }, [])
  const onRevoke = useCallback((agent: Agent) => setDanger({ kind: 'revoke', agent }), [])
  const onDelete = useCallback((agent: Agent) => setDanger({ kind: 'delete', agent }), [])

  useRegisterCommands(
    useMemo(
      () =>
        canWrite
          ? [
              {
                id: 'agents.add',
                label: t('actions.add'),
                icon: RadioTower,
                keywords: ['install', 'enroll', 'token'],
                onSelect: openWizard,
              },
            ]
          : [],
      [canWrite, t, openWizard],
    ),
  )

  const total = agents.data?.total ?? 0
  return (
    <>
      <PageHeader
        title={t('agents.title')}
        description={t('agents.description')}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={openWizard}>
              {t('actions.add')}
            </Button>
          ) : null
        }
      />

      <section aria-labelledby="agents-list-title" className="mb-10">
        <h2 id="agents-list-title" className="sr-only">
          {t('table.caption')}
        </h2>
        <AgentFilters
          q={list.q}
          onQueryChange={list.setQ}
          connection={connection}
          onConnectionChange={(value) => list.setFilter('state', value)}
          total={agents.data ? total : null}
        />
        <AgentsTable
          agents={agents.data?.items}
          loading={agents.isFetching}
          error={agents.error}
          onRetry={() => void agents.refetch()}
          pagination={{
            total,
            limit: list.limit,
            offset: list.offset,
            onOffsetChange: list.setOffset,
            onLimitChange: list.setLimit,
          }}
          canWrite={canWrite}
          onEdit={onEdit}
          onRevoke={onRevoke}
          onDelete={onDelete}
          empty={
            list.isFiltered ? (
              <EmptyState
                size="compact"
                title={t('empty.filteredTitle')}
                description={t('empty.filteredDescription')}
                action={
                  <Button size="sm" onClick={list.clearFilters}>
                    {t('common:filters.clearAll')}
                  </Button>
                }
              />
            ) : (
              <EmptyState
                icon={<RadioTower />}
                title={t('empty.title')}
                description={t('empty.description')}
                action={
                  canWrite ? (
                    <Button variant="primary" icon={<Plus />} onClick={openWizard}>
                      {t('actions.add')}
                    </Button>
                  ) : null
                }
              />
            )
          }
        />
      </section>

      <EnrollmentTokens canWrite={canWrite} />

      <AddAgentWizard open={wizardOpen && canWrite} onOpenChange={setWizardOpen} />

      <Sheet open={sheetOpen} onOpenChange={setSheetOpen}>
        {editing ? (
          <AgentSheetBody
            key={editing.session}
            agent={editing.agent}
            onDone={() => setSheetOpen(false)}
          />
        ) : null}
      </Sheet>

      <AgentDangerDialogs action={danger} onClose={() => setDanger(null)} />
    </>
  )
}
