import { useMemo } from 'react'

import { cn } from '@/lib/cn'

import { QR_QUIET_ZONE, qrShape } from '../../lib/qr'

export interface QrCodeProps {
  /** Encoded text (URL, otpauth URI). Generated locally, never sent anywhere. */
  value: string
  /** Accessible description of what the code opens. */
  label: string
  className?: string
}

/**
 * Scannable QR code as inline SVG. Always dark on white whatever the theme:
 * phone and TV scanners expect that contrast.
 */
export function QrCode({ value, label, className }: QrCodeProps) {
  const { size, path } = useMemo(() => qrShape(value), [value])
  const box = size + QR_QUIET_ZONE * 2
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${box} ${box}`}
      shapeRendering="crispEdges"
      className={cn('block aspect-square rounded-md border border-line', className)}
    >
      <rect width={box} height={box} fill="#ffffff" />
      <path d={path} fill="#0b0f14" />
    </svg>
  )
}
