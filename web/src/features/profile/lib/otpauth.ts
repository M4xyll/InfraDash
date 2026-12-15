/** Fields of an `otpauth://totp/Issuer:account?secret=…&issuer=…` URI. */
export interface OtpAuthInfo {
  issuer: string | null
  account: string | null
}

/** Reads the issuer and account shown by authenticator apps (null when unparsable). */
export function parseOtpAuth(uri: string): OtpAuthInfo {
  try {
    const url = new URL(uri)
    if (url.protocol !== 'otpauth:') return { issuer: null, account: null }
    const label = decodeURIComponent(url.pathname.replace(/^\/+/, '').replace(/^totp\//, ''))
    const [labelIssuer, account] = label.includes(':')
      ? [label.slice(0, label.indexOf(':')), label.slice(label.indexOf(':') + 1)]
      : [null, label]
    return {
      issuer: url.searchParams.get('issuer') ?? labelIssuer,
      account: account?.trim() || null,
    }
  } catch {
    return { issuer: null, account: null }
  }
}

/** Base32 secret in groups of four for manual entry ("JBSW Y3DP EHPK 3PXP"). */
export function groupSecret(secret: string): string {
  return (
    secret
      .replace(/\s+/g, '')
      .toUpperCase()
      .match(/.{1,4}/g) ?? []
  ).join(' ')
}
