import { Container, Layers } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { useController } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { Agent } from '@/api/types'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { useZodForm } from '@/components/forms/useZodForm'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Field } from '@/components/ui/Field'
import { SheetClose, SheetContent } from '@/components/ui/Sheet'
import { Switch } from '@/components/ui/Switch'
import { notify } from '@/components/ui/toast'
import { formatDuration, formatNumber } from '@/lib/format'
import { z } from '@/lib/zod'

import { useUpdateAgent } from '../api'
import { agentConnection } from '../lib/agentState'
import { REPORT_INTERVAL, reportsPerDay } from '../lib/interval'
import { useServerVersion } from '@/features/updates/api'
import { isNewerVersion } from '@/features/updates/lib/version'

import { CapabilityBadges } from './CapabilityBadges'
import { IntervalSlider } from './IntervalSlider'

const schema = z.object({
  report_interval_seconds: z
    .number()
    .int('common:validation.integer')
    .min(REPORT_INTERVAL.min, 'common:validation.tooSmall')
    .max(REPORT_INTERVAL.max, 'common:validation.tooLarge'),
  collect_docker: z.boolean(),
  collect_proxmox: z.boolean(),
})

type AgentSettings = z.infer<typeof schema>

export interface AgentSheetBodyProps {
  agent: Agent
  onDone: () => void
}

/** Reporting settings of one agent; applied by the agent on its next report. */
export function AgentSheetBody({ agent, onDone }: AgentSheetBodyProps) {
  const { t } = useTranslation('agents')
  const formId = useId()
  const update = useUpdateAgent()
  const form = useZodForm(schema, {
    defaultValues: {
      report_interval_seconds: agent.report_interval_seconds,
      collect_docker: agent.collect_docker,
      collect_proxmox: agent.collect_proxmox,
    },
  })
  const interval = useController({ control: form.control, name: 'report_interval_seconds' })
  const docker = useController({ control: form.control, name: 'collect_docker' })
  const proxmox = useController({ control: form.control, name: 'collect_proxmox' })
  const name = agent.hostname || agent.asset.name
  const revoked = agent.status === 'revoked'
  const { data: serverVersion } = useServerVersion()
  const updateAvailable = Boolean(
    serverVersion?.version && !revoked && isNewerVersion(agent.version, serverVersion.version),
  )

  const submit = async (values: AgentSettings) => {
    await update.mutateAsync({ id: agent.id, body: values })
    notify.success(t('toast.updated', { name }), t('toast.updatedHint'))
    onDone()
  }

  return (
    <SheetContent
      size="md"
      title={t('edit.title', { name })}
      description={t('edit.description')}
      footer={
        <>
          <SheetClose asChild>
            <Button variant="ghost">{t('common:actions.cancel')}</Button>
          </SheetClose>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={form.formState.isSubmitting}
            disabled={revoked}
          >
            {t('common:actions.save')}
          </Button>
        </>
      }
    >
      <div className="mb-5 flex flex-col gap-3 rounded-lg border border-line-subtle bg-surface-2/40 p-4">
        <div className="flex items-center justify-between gap-2">
          <span className="font-mono text-sm text-fg">{agent.hostname || agent.asset.name}</span>
          <StatusBadge kind="agent" status={agentConnection(agent)} />
        </div>
        <KeyValueGrid
          items={[
            {
              label: t('table.version'),
              value: (
                <span className="inline-flex items-center gap-1.5">
                  <span className="font-mono">{agent.version}</span>
                  {updateAvailable ? (
                    <Badge tone="accent">{t('table.updateAvailable')}</Badge>
                  ) : null}
                </span>
              ),
            },
            {
              label: t('table.platform'),
              value: agent.os ? `${agent.os}/${agent.arch}` : '',
              mono: true,
            },
            {
              label: t('table.lastSeen'),
              value: <TimeAgo date={agent.last_seen_at} fallback={t('table.never')} />,
            },
            {
              label: t('edit.lastInventory'),
              value: <TimeAgo date={agent.last_inventory_at} fallback={t('table.never')} />,
            },
            {
              label: t('table.capabilities'),
              value: <CapabilityBadges capabilities={agent.capabilities} />,
              wide: true,
            },
          ]}
        />
      </div>

      <Form id={formId} form={form} onSubmit={submit}>
        <FormError />
        <fieldset disabled={revoked} className="flex flex-col gap-5">
          <legend className="sr-only">{t('edit.legend')}</legend>
          <Field
            label={t('edit.interval')}
            labelAside={
              <span className="numeric text-sm font-semibold text-fg">
                {formatDuration(interval.field.value)}
              </span>
            }
            description={t('edit.intervalHelp', {
              count: reportsPerDay(interval.field.value),
              formatted: formatNumber(reportsPerDay(interval.field.value)),
            })}
            error={fieldErrorMessage(interval.fieldState.error)}
          >
            <IntervalSlider
              value={interval.field.value}
              onChange={interval.field.onChange}
              disabled={revoked}
            />
          </Field>

          <CollectorSwitch
            icon={<Container />}
            label={t('edit.collectDocker')}
            description={t('edit.collectDockerHelp')}
            notDetected={!agent.capabilities.includes('docker') ? t('edit.notDetected') : null}
            checked={docker.field.value}
            onChange={docker.field.onChange}
            disabled={revoked}
          />
          <CollectorSwitch
            icon={<Layers />}
            label={t('edit.collectProxmox')}
            description={t('edit.collectProxmoxHelp')}
            notDetected={!agent.capabilities.includes('proxmox') ? t('edit.notDetected') : null}
            checked={proxmox.field.value}
            onChange={proxmox.field.onChange}
            disabled={revoked}
          />
        </fieldset>
        {revoked ? <p className="text-sm text-fg-subtle">{t('edit.revokedHint')}</p> : null}
      </Form>
    </SheetContent>
  )
}

interface CollectorSwitchProps {
  icon: ReactNode
  label: string
  description: string
  notDetected: string | null
  checked: boolean
  onChange: (checked: boolean) => void
  disabled: boolean
}

function CollectorSwitch({
  icon,
  label,
  description,
  notDetected,
  checked,
  onChange,
  disabled,
}: CollectorSwitchProps) {
  return (
    <div className="flex gap-3 rounded-md border border-line-subtle bg-surface-2/40 px-3 py-3">
      <span aria-hidden className="mt-0.5 text-fg-subtle [&_svg]:size-4">
        {icon}
      </span>
      <Switch
        className="flex-1"
        checked={checked}
        onCheckedChange={onChange}
        disabled={disabled}
        label={label}
        description={
          <>
            {description}
            {notDetected ? <span className="mt-1 block text-fg-faint">{notDetected}</span> : null}
          </>
        }
      />
    </div>
  )
}
