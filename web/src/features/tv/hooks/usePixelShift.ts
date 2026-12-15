import { useState } from 'react'

import { useInterval } from '@/lib/hooks/useInterval'

import { pixelShift } from '../lib/pixelShift'

/** Every few minutes the layout moves by a few pixels (burn-in protection). */
export function usePixelShift(intervalMs = 3 * 60_000, amplitude = 4): { x: number; y: number } {
  const [step, setStep] = useState(0)
  useInterval(() => setStep((s) => s + 1), intervalMs)
  return pixelShift(step, amplitude)
}
