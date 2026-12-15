/**
 * Ready-to-copy snippets for `POST /api/v1/backups/jobs/{id}/report`, the
 * endpoint backup scripts call with an API token. The token is always a
 * shell variable placeholder: real tokens never appear in the UI.
 */
import type { BackupStatus } from '@/api/types'

/** Shell variable the snippets read the API token from. */
export const TOKEN_VARIABLE = 'INFRADASH_TOKEN'

/** Absolute URL of a job's report endpoint. */
export function reportUrl(origin: string, jobId: string): string {
  return `${origin.replace(/\/+$/, '')}/api/v1/backups/jobs/${encodeURIComponent(jobId)}/report`
}

/** Escapes a value for a single-quoted shell string. */
export function shellQuote(value: string): string {
  return `'${value.replace(/'/g, `'\\''`)}'`
}

export interface ReportExample {
  status: BackupStatus
  sizeBytes?: number | null
  message?: string
}

/** One-shot curl reporting a fixed result. */
export function buildReportCurl(origin: string, jobId: string, example: ReportExample): string {
  const body: Record<string, string | number> = { status: example.status }
  if (typeof example.sizeBytes === 'number' && example.sizeBytes >= 0) {
    body.size_bytes = Math.round(example.sizeBytes)
  }
  if (example.message) body.message = example.message
  return [
    'curl -fsS -X POST \\',
    `  -H "Authorization: Bearer $${TOKEN_VARIABLE}" \\`,
    '  -H "Content-Type: application/json" \\',
    `  -d ${shellQuote(JSON.stringify(body))} \\`,
    `  ${shellQuote(reportUrl(origin, jobId))}`,
  ].join('\n')
}

/**
 * Wrapper for an existing backup command: runs it, then reports success or
 * failure with the exit code and duration. `command` is shown verbatim.
 */
export function buildWrapperScript(origin: string, jobId: string, command: string): string {
  return [
    '#!/bin/sh',
    `# Export ${TOKEN_VARIABLE} (an API token with storage:write) before running.`,
    'started=$(date +%s)',
    `if ${command}; then status=success; else status=failed; fi`,
    'elapsed=$(( $(date +%s) - started ))',
    'curl -fsS -X POST \\',
    `  -H "Authorization: Bearer $${TOKEN_VARIABLE}" \\`,
    '  -H "Content-Type: application/json" \\',
    `  -d "{\\"status\\":\\"$status\\",\\"message\\":\\"finished in \${elapsed}s\\"}" \\`,
    `  ${shellQuote(reportUrl(origin, jobId))}`,
  ].join('\n')
}
