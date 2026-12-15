import { Terminal } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { BackupJob, BackupStatus } from '@/api/types'
import { CodeBlock } from '@/components/ui/CodeBlock'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { Field } from '@/components/ui/Field'
import { Input } from '@/components/ui/Input'
import { Select } from '@/components/ui/Select'

import { buildReportCurl, buildWrapperScript, TOKEN_VARIABLE } from '../lib/reportSnippet'
import { BACKUP_STATUSES } from '../lib/targetTypes'
import { ReportFieldsReference } from './ReportFieldsReference'

/** Statuses a script would report (`unknown` is the "never reported" state). */
const REPORTABLE = BACKUP_STATUSES.filter((s) => s !== 'unknown')
const DEFAULT_COMMAND = '/usr/local/bin/backup.sh'
/** Typical size of a nightly run, so the example shows the field's unit (bytes). */
const EXAMPLE_SIZE = 52_613_349_376

export interface ReportHelperDialogProps {
  job: BackupJob | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

/**
 * Copy-ready examples for `POST /backups/jobs/{id}/report`. The token is a
 * shell variable: the UI never sees nor prints a real token.
 */
export function ReportHelperDialog({ job, open, onOpenChange }: ReportHelperDialogProps) {
  const { t } = useTranslation('backups')
  const [status, setStatus] = useState<BackupStatus>('success')
  const [command, setCommand] = useState('')
  const origin = window.location.origin
  const jobId = job?.id ?? ''

  const curl = useMemo(
    () =>
      buildReportCurl(origin, jobId, {
        status,
        sizeBytes: status === 'success' || status === 'warning' ? EXAMPLE_SIZE : null,
        message: t(`report.exampleMessage.${status}`),
      }),
    [origin, jobId, status, t],
  )
  const wrapper = useMemo(
    () => buildWrapperScript(origin, jobId, command.trim() || DEFAULT_COMMAND),
    [origin, jobId, command],
  )

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        size="xl"
        icon={<Terminal />}
        title={t('report.title', { name: job?.name ?? '' })}
        description={t('report.description')}
      >
        <div className="flex flex-col gap-5">
          <p className="rounded-md border border-accent-line bg-accent-soft px-3 py-2.5 text-sm text-fg-muted">
            <Trans
              t={t}
              i18nKey="report.token"
              values={{ variable: TOKEN_VARIABLE, permission: 'storage:write' }}
              components={{
                code: (
                  <code className="rounded-xs bg-surface-2 px-1 font-mono text-[0.8em] text-fg" />
                ),
                profile: (
                  <Link
                    to="/profile"
                    className="font-medium text-accent-ink underline-offset-2 hover:underline"
                  />
                ),
              }}
            />
          </p>

          <section aria-labelledby="report-oneshot" className="flex flex-col gap-2.5">
            <div className="flex flex-wrap items-end justify-between gap-3">
              <div className="min-w-0">
                <h3 id="report-oneshot" className="text-sm font-semibold text-fg">
                  {t('report.oneShot')}
                </h3>
                <p className="text-xs text-fg-subtle">{t('report.oneShotHint')}</p>
              </div>
              <Field label={t('report.status')} className="w-40">
                <Select<BackupStatus>
                  value={status}
                  onValueChange={setStatus}
                  size="sm"
                  options={REPORTABLE.map((s) => ({
                    value: s,
                    label: t(`common:status.backup.${s}`),
                  }))}
                />
              </Field>
            </div>
            <CodeBlock code={curl} copyLabel={t('report.copy')} />
          </section>

          <section aria-labelledby="report-wrapper" className="flex flex-col gap-2.5">
            <div className="min-w-0">
              <h3 id="report-wrapper" className="text-sm font-semibold text-fg">
                {t('report.wrapper')}
              </h3>
              <p className="text-xs text-fg-subtle">{t('report.wrapperHint')}</p>
            </div>
            <Field label={t('report.command')}>
              <Input
                value={command}
                onChange={(e) => setCommand(e.target.value)}
                placeholder={DEFAULT_COMMAND}
                autoComplete="off"
                spellCheck={false}
                mono
                size="sm"
              />
            </Field>
            <CodeBlock code={wrapper} copyLabel={t('report.copy')} />
          </section>

          <ReportFieldsReference />
        </div>
      </DialogContent>
    </Dialog>
  )
}
