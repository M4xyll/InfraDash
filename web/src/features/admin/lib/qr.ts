import QRCode from 'qrcode'

/** Modules of quiet zone around the symbol (the QR spec asks for 4). */
export const QR_QUIET_ZONE = 4

/** A QR symbol as one SVG path, in module units. */
export interface QrShape {
  /** Modules per side, without the quiet zone. */
  size: number
  /** `d` attribute: one rectangle per horizontal run of dark modules. */
  path: string
}

/**
 * Encodes `text` locally (nothing leaves the browser: the payload may be a
 * secret) and returns an SVG path. Horizontal runs are merged so the path
 * stays small and renders crisply at any size, without canvas or data URLs.
 */
export function qrShape(text: string): QrShape {
  const { modules } = QRCode.create(text, { errorCorrectionLevel: 'M' })
  const { size } = modules
  const parts: string[] = []
  for (let y = 0; y < size; y++) {
    let x = 0
    while (x < size) {
      if (!modules.get(y, x)) {
        x++
        continue
      }
      const start = x
      while (x < size && modules.get(y, x)) x++
      const run = x - start
      parts.push(`M${start + QR_QUIET_ZONE} ${y + QR_QUIET_ZONE}h${run}v1h-${run}z`)
    }
  }
  return { size, path: parts.join('') }
}
