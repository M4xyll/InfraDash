import { ChevronRight, ExternalLink, ShieldCheck } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Bytes } from '@/components/data/Units'
import { CopyButton } from '@/components/ui/CopyButton'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'

import { useInstallInfo } from '../../api'

/** Collapsible "Verify the binaries": version, SHA-256 of each build, checksums.txt link. */
export function ChecksumsPanel() {
  const { t } = useTranslation('agents')
  const [open, setOpen] = useState(false)
  const panelId = useId()
  const info = useInstallInfo(open)
  const checksumsUrl = info.data
    ? `${info.data.server_url.replace(/\/+$/, '')}/api/agent/v1/download/checksums.txt`
    : null
  return (
    <div className="rounded-lg border border-line-subtle">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((o) => !o)}
        className="flex w-full items-center gap-2 rounded-lg px-3 py-2.5 text-left text-sm font-medium text-fg-muted transition-colors hover:bg-surface-2/60 hover:text-fg"
      >
        <ShieldCheck className="size-4 text-fg-subtle" aria-hidden />
        <span className="flex-1">{t('wizard.install.verify')}</span>
        <ChevronRight
          className={cn('size-4 transition-transform duration-150', open && 'rotate-90')}
          aria-hidden
        />
      </button>
      {open ? (
        <div id={panelId} className="flex flex-col gap-3 border-t border-line-subtle px-3 py-3">
          <p className="text-xs text-fg-subtle">{t('wizard.install.verifyHelp')}</p>
          {info.isPending ? (
            <div className="flex flex-col gap-2" aria-hidden>
              <Skeleton className="h-4 w-1/2" />
              <Skeleton className="h-4 w-full" />
              <Skeleton className="h-4 w-full" />
            </div>
          ) : info.error ? (
            <p className="text-sm text-down">{t('wizard.install.verifyError')}</p>
          ) : info.data ? (
            <>
              <p className="text-xs text-fg-muted">
                {t('wizard.install.version', { version: info.data.version })}
              </p>
              <ul className="flex flex-col divide-y divide-line-subtle rounded-md border border-line-subtle bg-surface-inset">
                {info.data.binaries.map((b) => (
                  <li
                    key={`${b.os}-${b.arch}-${b.binary}`}
                    className="flex flex-col gap-0.5 px-3 py-2"
                  >
                    <span className="flex flex-wrap items-center gap-x-2 text-xs text-fg">
                      <span className="font-mono">{b.binary}</span>
                      <span className="font-mono text-fg-subtle">
                        {b.os}/{b.arch}
                      </span>
                      <span className="text-fg-faint">
                        <Bytes value={b.size} />
                      </span>
                    </span>
                    <span className="flex items-center gap-1">
                      <code className="min-w-0 flex-1 font-mono text-[0.68rem] break-all text-fg-muted">
                        {b.sha256}
                      </code>
                      <CopyButton value={b.sha256} size="xs" label={t('wizard.install.copyHash')} />
                    </span>
                  </li>
                ))}
              </ul>
              {checksumsUrl ? (
                <a
                  href={checksumsUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 self-start rounded-xs text-xs text-accent-ink underline-offset-2 hover:underline"
                >
                  checksums.txt
                  <ExternalLink className="size-3" aria-hidden />
                  <span className="sr-only">{t('wizard.install.opensInNewTab')}</span>
                </a>
              ) : null}
            </>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}
