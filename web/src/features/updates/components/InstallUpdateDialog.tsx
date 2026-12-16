import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { api } from '@/api/client'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'

import { applyUpdate, useUpdateJob, type ServerVersion } from '../api'
import { InstallBody } from './InstallBody'

/**
 * Once the sidecar reports the image pulled and rolled, the server restarts:
 * poll the public version endpoint until it answers with the target version,
 * at most this long (the image pull has already finished by then).
 */
const VERIFY_DEADLINE_MS = 4 * 60_000
const VERIFY_INTERVAL_MS = 3_000
/** How long the success message stays before the page reloads. */
const RELOAD_DELAY_MS = 1_500

export type InstallPhase = 'confirm' | 'running' | 'verifying' | 'success' | 'failed'

/**
 * The whole "Install update" flow: confirm, run the sidecar job with its live
 * log, wait for the restarted server to report the new version, reload.
 */
export function useInstallUpdate() {
  const { t } = useTranslation('updates')
  const [version, setVersion] = useState<string | null>(null)
  const [open, setOpen] = useState(false)
  const [jobId, setJobId] = useState<string | null>(null)
  const [succeeded, setSucceeded] = useState(false)
  const [failed, setFailed] = useState(false)
  const [applyError, setApplyError] = useState<string | null>(null)
  const job = useUpdateJob(jobId)
  const deadlineRef = useRef(0)

  const openDialog = (target: string) => {
    setVersion(target)
    setJobId(null)
    setSucceeded(false)
    setFailed(false)
    setApplyError(null)
    setOpen(true)
  }

  const close = () => {
    setOpen(false)
    setVersion(null)
    setJobId(null)
    setSucceeded(false)
    setFailed(false)
    setApplyError(null)
  }

  const start = async () => {
    if (!version) return
    setApplyError(null)
    try {
      const { job_id } = await applyUpdate(version)
      deadlineRef.current = Date.now() + VERIFY_DEADLINE_MS
      setJobId(job_id)
    } catch (err) {
      setApplyError(err instanceof Error ? err.message : t('install.errors.apply'))
    }
  }

  // The phase is derived from the sidecar job status; `succeeded`/`failed`
  // carry the outcomes decided by the verification loop below.
  const status = job.data?.status
  const phase: InstallPhase = succeeded
    ? 'success'
    : failed || status === 'failed'
      ? 'failed'
      : status === 'done'
        ? 'verifying'
        : jobId
          ? 'running'
          : 'confirm'

  // While verifying: poll the version endpoint until it reports the target.
  useEffect(() => {
    if (phase !== 'verifying' || !version) return
    const timer = window.setInterval(() => {
      if (Date.now() > deadlineRef.current) {
        setFailed(true)
        return
      }
      void api
        .get<ServerVersion>('/version')
        .then((v) => {
          if (v.version === version.replace(/^v/, '')) {
            setSucceeded(true)
            window.setTimeout(() => window.location.reload(), RELOAD_DELAY_MS)
          }
        })
        .catch(() => {
          // Still restarting; keep polling.
        })
    }, VERIFY_INTERVAL_MS)
    return () => window.clearInterval(timer)
  }, [phase, version])

  const installError =
    phase === 'failed' ? job.data?.error || applyError || t('install.errors.generic') : applyError

  const footer =
    phase === 'confirm' ? (
      <>
        <Button variant="ghost" onClick={close}>
          {t('common:actions.cancel')}
        </Button>
        <Button onClick={() => void start()}>{t('install.confirm')}</Button>
      </>
    ) : phase === 'failed' ? (
      <Button variant="outline" onClick={close}>
        {t('common:actions.close')}
      </Button>
    ) : undefined

  return {
    openDialog,
    element: version ? (
      <Dialog open={open} onOpenChange={(next) => !next && close()}>
        <DialogContent
          title={t('install.title', { version: version.replace(/^v/, '') })}
          description={phase === 'confirm' ? t('install.description') : t(`install.phase.${phase}`)}
          size="lg"
          dismissible={phase === 'confirm'}
          footer={footer}
        >
          <InstallBody phase={phase} jobLog={job.data?.log} error={installError} />
        </DialogContent>
      </Dialog>
    ) : null,
  }
}
