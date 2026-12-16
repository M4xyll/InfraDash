import { Radio } from 'lucide-react'
import { Slider } from 'radix-ui'
import { useTranslation } from 'react-i18next'
import { useFormContext, useWatch } from 'react-hook-form'

import { cn } from '@/lib/cn'

import type { SettingsFormInput } from '../lib/schema'
import { SettingsSection } from './SettingsSection'

/** Cadence stops of the realtime pushes, in ms (500 ms … 10 s). */
const REALTIME_STOPS: readonly number[] = [500, 1_000, 2_000, 3_000, 5_000, 10_000]

/** Marks under the track, at stops that read well. */
const MARKS = [500, 1_000, 3_000, 10_000]

const DEFAULT_UPDATE_MS = 5_000

/** `500` → "500 ms", `1000` → "1 s". */
function formatUpdateInterval(ms: number): string {
  return ms < 1_000 ? `${ms} ms` : `${ms / 1_000} s`
}

function stopToMs(index: number): number {
  return (
    REALTIME_STOPS[Math.min(Math.max(index, 0), REALTIME_STOPS.length - 1)] ?? DEFAULT_UPDATE_MS
  )
}

function msToStop(ms: number): number {
  let best = 0
  for (let i = 1; i < REALTIME_STOPS.length; i++) {
    const value = REALTIME_STOPS[i] ?? DEFAULT_UPDATE_MS
    const bestValue = REALTIME_STOPS[best] ?? DEFAULT_UPDATE_MS
    if (Math.abs(value - ms) < Math.abs(bestValue - ms)) best = i
  }
  return best
}

/**
 * Cadence at which the server pushes live values (bandwidth.total) to open
 * dashboards. Stepped slider over the server's 500 ms..10 s range.
 */
export function RealtimeSection() {
  const { t } = useTranslation('settings')
  const { control, setValue } = useFormContext<SettingsFormInput>()
  const updateMs = useWatch({ control, name: 'realtime.update_ms' })
  const index = msToStop(typeof updateMs === 'number' ? updateMs : DEFAULT_UPDATE_MS)
  return (
    <SettingsSection
      id="realtime"
      icon={<Radio />}
      title={t('sections.realtime.title')}
      description={t('sections.realtime.description')}
    >
      <div className="flex flex-col gap-3">
        <div className="flex items-baseline justify-between gap-4">
          <label htmlFor="realtime-update-ms" className="text-sm font-medium text-fg">
            {t('fields.updateMs.label')}
          </label>
          <span className="numeric text-sm font-semibold text-fg">
            {formatUpdateInterval(typeof updateMs === 'number' ? updateMs : DEFAULT_UPDATE_MS)}
          </span>
        </div>
        <Slider.Root
          min={0}
          max={REALTIME_STOPS.length - 1}
          step={1}
          value={[index]}
          onValueChange={([i]) =>
            setValue('realtime.update_ms', stopToMs(i ?? index), { shouldDirty: true })
          }
          className="relative flex h-5 w-full touch-none items-center select-none"
        >
          <Slider.Track className="relative h-1.5 grow overflow-hidden rounded-full bg-surface-3">
            <Slider.Range className="absolute h-full rounded-full bg-accent" />
          </Slider.Track>
          <Slider.Thumb
            id="realtime-update-ms"
            aria-label={t('fields.updateMs.label')}
            aria-valuetext={formatUpdateInterval(stopToMs(index))}
            className={cn(
              'block size-4 rounded-full border-2 border-accent bg-surface-1 shadow-sm',
              'transition-[box-shadow,transform] duration-150 hover:scale-110',
              'focus-visible:ring-4 focus-visible:ring-accent/25 focus-visible:outline-none',
              'motion-reduce:transition-none',
            )}
          />
        </Slider.Root>
        <div aria-hidden className="relative h-4 text-2xs text-fg-faint">
          {MARKS.map((mark) => {
            const pct = (msToStop(mark) / (REALTIME_STOPS.length - 1)) * 100
            return (
              <span
                key={mark}
                className="absolute numeric"
                style={{
                  left: `${pct}%`,
                  transform: `translateX(${pct === 0 ? '0' : pct === 100 ? '-100%' : '-50%'})`,
                }}
              >
                {formatUpdateInterval(mark)}
              </span>
            )
          })}
        </div>
        <p className="text-xs text-fg-subtle">{t('fields.updateMs.hint')}</p>
      </div>
    </SettingsSection>
  )
}
