/**
 * IPv4 / IPv6 network maths for the subnet form preview and the IP grid.
 * Every value is a BigInt so IPv6 (128-bit) is exact; IPv4 shares the code.
 * The server stays authoritative (it normalises and validates on save); this
 * module only needs to agree with it for previews and suggestions.
 */
import { ipToBigInt, ipVersion } from '@/lib/ip'

export type IPVersion = 4 | 6

/** Address width in bits per family. */
export const ADDRESS_BITS: Record<IPVersion, number> = { 4: 32, 6: 128 }

/** Smallest prefix the server accepts (IPv4 ≥ /8, IPv6 ≥ /32). */
export const MIN_PREFIX: Record<IPVersion, number> = { 4: 8, 6: 32 }

/** A parsed address. */
export interface ParsedAddress {
  version: IPVersion
  value: bigint
}

/** Everything the subnet preview shows about a CIDR. */
export interface CidrInfo {
  version: IPVersion
  prefix: number
  /** Number of host bits (32/128 − prefix). */
  hostBits: number
  /** Address typed by the user (may have host bits set). */
  address: bigint
  network: bigint
  /** Last address of the range (the IPv4 broadcast). */
  last: bigint
  /** IPv4 broadcast (null for IPv6 and for IPv4 /31 and /32). */
  broadcast: bigint | null
  firstUsable: bigint
  lastUsable: bigint
  /** Addresses in the range (2^hostBits). */
  size: bigint
  /** Host addresses (size minus network/broadcast, or minus the IPv6 subnet-router anycast). */
  usable: bigint
  /** True when the typed address is the network address (no host bits set). */
  isNetworkAddress: boolean
  /** Canonical "network/prefix" text, as the server will store it. */
  normalized: string
}

/** Parses an IPv4 or IPv6 address (no prefix). */
export function parseAddress(text: string): ParsedAddress | null {
  const value = text.trim()
  const version = ipVersion(value)
  if (version === null) return null
  const numeric = ipToBigInt(value)
  return numeric === null ? null : { version, value: numeric }
}

/** Formats an IPv4 integer as a dotted quad. */
export function formatIPv4(value: bigint): string {
  const n = BigInt.asUintN(32, value)
  return [24n, 16n, 8n, 0n].map((shift) => String((n >> shift) & 0xffn)).join('.')
}

/** Formats an IPv6 integer in RFC 5952 canonical form (lower case, longest zero run as "::"). */
export function formatIPv6(value: bigint): string {
  const n = BigInt.asUintN(128, value)
  const hextets: number[] = []
  for (let i = 7; i >= 0; i--) hextets.push(Number((n >> BigInt(i * 16)) & 0xffffn))

  // Longest run of two or more zero hextets (leftmost on ties) collapses to "::".
  let bestStart = -1
  let bestLength = 0
  let runStart = -1
  for (let i = 0; i <= 8; i++) {
    if (i < 8 && hextets[i] === 0) {
      if (runStart === -1) runStart = i
    } else if (runStart !== -1) {
      const length = i - runStart
      if (length > bestLength && length >= 2) {
        bestStart = runStart
        bestLength = length
      }
      runStart = -1
    }
  }
  const hex = hextets.map((h) => h.toString(16))
  if (bestStart === -1) return hex.join(':')
  const head = hex.slice(0, bestStart).join(':')
  const tail = hex.slice(bestStart + bestLength).join(':')
  return `${head}::${tail}`
}

/** Formats an address of either family. */
export function formatAddress(value: bigint, version: IPVersion): string {
  return version === 4 ? formatIPv4(value) : formatIPv6(value)
}

/** Splits "addr/prefix"; null when the text is not CIDR-shaped. */
function splitCidr(text: string): { address: string; prefix: number } | null {
  const value = text.trim()
  const slash = value.indexOf('/')
  if (slash === -1) return null
  const prefixText = value.slice(slash + 1)
  if (!/^(0|[1-9]\d{0,2})$/.test(prefixText)) return null
  return { address: value.slice(0, slash), prefix: Number(prefixText) }
}

/** Mask with the top `prefix` bits set, for a `bits`-wide address. */
function networkMask(prefix: number, bits: number): bigint {
  const hostBits = BigInt(bits - prefix)
  const all = (1n << BigInt(bits)) - 1n
  return all ^ ((1n << hostBits) - 1n)
}

/**
 * Parses "address/prefix" (host bits allowed) and computes the network,
 * broadcast, usable range and size. Null when invalid.
 *
 * Usable range rules (mirroring the server's free-address listing):
 *   IPv4 ≤ /30 : network+1 … broadcast−1
 *   IPv4 /31   : both addresses (RFC 3021), /32: the single address
 *   IPv6       : skips the subnet-router anycast (network address);
 *                /127 keeps both (RFC 6164), /128 the single address
 */
export function parseCidr(text: string): CidrInfo | null {
  const parts = splitCidr(text)
  if (!parts) return null
  const parsed = parseAddress(parts.address)
  if (!parsed) return null
  const bits = ADDRESS_BITS[parsed.version]
  if (parts.prefix > bits) return null

  const hostBits = bits - parts.prefix
  const mask = networkMask(parts.prefix, bits)
  const network = parsed.value & mask
  const size = 1n << BigInt(hostBits)
  const last = network + size - 1n

  let firstUsable = network
  let lastUsable = last
  let broadcast: bigint | null = null
  if (parsed.version === 4 && hostBits >= 2) {
    broadcast = last
    firstUsable = network + 1n
    lastUsable = last - 1n
  } else if (parsed.version === 6 && hostBits >= 2) {
    firstUsable = network + 1n
  }
  const usable = lastUsable - firstUsable + 1n

  return {
    version: parsed.version,
    prefix: parts.prefix,
    hostBits,
    address: parsed.value,
    network,
    last,
    broadcast,
    firstUsable,
    lastUsable,
    size,
    usable,
    isNetworkAddress: parsed.value === network,
    normalized: `${formatAddress(network, parsed.version)}/${parts.prefix}`,
  }
}

/** True when `address` (text) belongs to the network. */
export function cidrContains(
  info: Pick<CidrInfo, 'version' | 'network' | 'last'>,
  address: string,
) {
  const parsed = parseAddress(address)
  if (!parsed || parsed.version !== info.version) return false
  return parsed.value >= info.network && parsed.value <= info.last
}

/** Suggested gateway: the first usable address. */
export function suggestGateway(info: CidrInfo): string {
  return formatAddress(info.firstUsable, info.version)
}

/** Address at `index` (0 = network address) inside the network. */
export function addressAt(info: Pick<CidrInfo, 'version' | 'network'>, index: number | bigint) {
  return formatAddress(info.network + BigInt(index), info.version)
}

/** Text after the last separator, used for compact labels ("10.0.0.37" → "37"). */
export function lastOctet(address: string): string {
  const dot = address.lastIndexOf('.')
  return dot === -1 ? address : address.slice(dot + 1)
}
