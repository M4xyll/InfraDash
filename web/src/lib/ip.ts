/**
 * IP helpers for display and client-side sorting/validation. The server is
 * authoritative for IPAM maths; these only need to be correct for ordering
 * and form validation.
 */

const IPV4_OCTET = '(25[0-5]|2[0-4]\\d|1\\d\\d|[1-9]?\\d)'
const IPV4_RE = new RegExp(`^${IPV4_OCTET}(\\.${IPV4_OCTET}){3}$`)

/** True for a dotted-quad IPv4 address without leading zeros. */
export function isIPv4(value: string): boolean {
  return IPV4_RE.test(value)
}

/** Expands an IPv6 address to 8 hextets, or null when invalid. */
function ipv6Hextets(value: string): number[] | null {
  let input = value
  const zone = input.indexOf('%')
  if (zone !== -1) input = input.slice(0, zone)
  if (!/^[0-9a-fA-F:.]+$/.test(input)) return null
  const lastColon = input.lastIndexOf(':')
  if (lastColon === -1) return null

  // Embedded IPv4 tail (e.g. ::ffff:192.0.2.1) becomes two hextets.
  const last = input.slice(lastColon + 1)
  if (last.includes('.')) {
    if (!isIPv4(last)) return null
    const [a = 0, b = 0, c = 0, d = 0] = last.split('.').map(Number)
    input = `${input.slice(0, lastColon + 1)}${((a << 8) | b).toString(16)}:${((c << 8) | d).toString(16)}`
  }

  const halves = input.split('::')
  if (halves.length > 2) return null
  const parse = (part: string): number[] | null => {
    if (part === '') return []
    const out: number[] = []
    for (const group of part.split(':')) {
      if (!/^[0-9a-fA-F]{1,4}$/.test(group)) return null
      out.push(parseInt(group, 16))
    }
    return out
  }
  const head = parse(halves[0] ?? '')
  const tail = halves.length === 2 ? parse(halves[1] ?? '') : []
  if (!head || !tail) return null
  const total = head.length + tail.length
  if (halves.length === 2) {
    if (total > 7) return null
    return [...head, ...new Array<number>(8 - total).fill(0), ...tail]
  }
  return total === 8 ? head : null
}

/** True for a valid IPv6 address (compressed forms and IPv4 tails accepted). */
export function isIPv6(value: string): boolean {
  return value.includes(':') && ipv6Hextets(value) !== null
}

/** True for any valid IP address. */
export function isIP(value: string): boolean {
  return isIPv4(value) || isIPv6(value)
}

/** IP version of a valid address, or null. */
export function ipVersion(value: string): 4 | 6 | null {
  if (isIPv4(value)) return 4
  if (isIPv6(value)) return 6
  return null
}

/** True for "addr/prefix" with a prefix in range for the address family. */
export function isCIDR(value: string): boolean {
  const slash = value.indexOf('/')
  if (slash === -1) return false
  const addr = value.slice(0, slash)
  const prefixText = value.slice(slash + 1)
  if (!/^(0|[1-9]\d{0,2})$/.test(prefixText)) return false
  const prefix = Number(prefixText)
  const version = ipVersion(addr)
  if (version === 4) return prefix <= 32
  if (version === 6) return prefix <= 128
  return false
}

/** Numeric value of an IP (BigInt), or null when invalid. */
export function ipToBigInt(value: string): bigint | null {
  if (isIPv4(value)) {
    return value.split('.').reduce((acc, octet) => (acc << 8n) + BigInt(Number(octet)), 0n)
  }
  const hextets = value.includes(':') ? ipv6Hextets(value) : null
  if (!hextets) return null
  return hextets.reduce((acc, h) => (acc << 16n) + BigInt(h), 0n)
}

/**
 * Comparator for sorting addresses (and CIDRs, by network then prefix):
 * IPv4 before IPv6, numeric order within a family, invalid values last
 * (lexicographic among themselves).
 */
export function compareIPs(a: string, b: string): number {
  const [addrA, prefixA] = splitCidr(a)
  const [addrB, prefixB] = splitCidr(b)
  const va = ipVersion(addrA)
  const vb = ipVersion(addrB)
  if (va === null || vb === null) {
    if (va === null && vb === null) return a.localeCompare(b)
    return va === null ? 1 : -1
  }
  if (va !== vb) return va - vb
  const na = ipToBigInt(addrA) ?? 0n
  const nb = ipToBigInt(addrB) ?? 0n
  if (na !== nb) return na < nb ? -1 : 1
  return prefixA - prefixB
}

function splitCidr(value: string): [string, number] {
  const slash = value.indexOf('/')
  if (slash === -1) return [value, -1]
  return [value.slice(0, slash), Number(value.slice(slash + 1)) || 0]
}
