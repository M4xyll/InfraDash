import { Slider } from 'radix-ui'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { formatDuration } from '@/lib/format'

import { INTERVAL_STOPS, intervalToStop, stopToInterval } from '../lib/interval'

export interface IntervalSliderProps {
  value: number
  onChange: (seconds: number) => void
  disabled?: boolean
  id?: string
  'aria-describedby'?: string
}

/** Marks under the track, at stops that read well. */
const MARKS = [5, 60, 300, 3600]

/**
 * Report interval on a stepped, non-linear scale (5 s … 1 h). Arrow keys
 * move one stop; the value text is announced as a duration.
 */
export function IntervalSlider({ value, onChange, disabled, id, ...aria }: IntervalSliderProps) {
  const { t } = useTranslation('agents')
  const index = intervalToStop(value)
  const last = INTERVAL_STOPS.length - 1
  return (
    <div className="flex flex-col gap-2">
      <Slider.Root
        min={0}
        max={last}
        step={1}
        value={[index]}
        disabled={disabled}
        onValueChange={([i]) => onChange(stopToInterval(i ?? index))}
        className={cn(
          'relative flex h-5 w-full touch-none items-center select-none',
          disabled && 'opacity-50',
        )}
      >
        <Slider.Track className="relative h-1.5 grow overflow-hidden rounded-full bg-surface-3">
          <Slider.Range className="absolute h-full rounded-full bg-accent" />
        </Slider.Track>
        <Slider.Thumb
          id={id}
          aria-label={t('edit.interval')}
          aria-valuetext={formatDuration(value)}
          aria-describedby={aria['aria-describedby']}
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
          const pct = (intervalToStop(mark) / last) * 100
          return (
            <span
              key={mark}
              className="absolute numeric"
              style={{
                left: `${pct}%`,
                transform: `translateX(${pct === 0 ? '0' : pct === 100 ? '-100%' : '-50%'})`,
              }}
            >
              {formatDuration(mark)}
            </span>
          )
        })}
      </div>
    </div>
  )
}
