/** Context written in the header of the exported recovery codes. */
export interface RecoveryExportContext {
  instanceName: string
  username: string
  /** Address of the instance (window.location.origin). */
  origin: string
  generatedAt: Date
}

/**
 * Plain-text export of recovery codes: a short header saying what they are
 * and how to use them, then one code per line (easy to print or paste into
 * a password manager). CRLF endings open cleanly in every text editor.
 */
export function recoveryCodesText(codes: readonly string[], ctx: RecoveryExportContext): string {
  const lines = [
    `InfraDash recovery codes — ${ctx.instanceName}`,
    `Account: ${ctx.username}`,
    `Instance: ${ctx.origin}`,
    `Generated: ${ctx.generatedAt.toISOString()}`,
    '',
    'Each code can be used once instead of a code from your authenticator app.',
    'Keep them somewhere safe and private.',
    '',
    ...codes,
    '',
  ]
  return lines.join('\r\n')
}

/** Safe file name: "infradash-<instance>-recovery-codes.txt". */
export function recoveryCodesFilename(instanceName: string): string {
  const slug = instanceName
    .normalize('NFKD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 40)
  return slug && slug !== 'infradash'
    ? `infradash-${slug}-recovery-codes.txt`
    : 'infradash-recovery-codes.txt'
}

/** Saves `text` as a file through a temporary object URL (nothing leaves the browser). */
export function downloadTextFile(filename: string, text: string): void {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.rel = 'noopener'
  document.body.appendChild(link)
  link.click()
  link.remove()
  // Give the browser a moment to start the download before revoking.
  window.setTimeout(() => URL.revokeObjectURL(url), 1_000)
}
