import { Section, Specimen } from '../Section'

const SURFACES = ['bg', 'surface-1', 'surface-2', 'surface-3', 'surface-inset']
const TEXT = ['fg', 'fg-muted', 'fg-subtle', 'fg-faint']
const STATUS = ['up', 'down', 'degraded', 'unknown', 'maintenance']
const CHART = [1, 2, 3, 4, 5, 6, 7, 8]

function Swatch({ name, varName }: { name: string; varName: string }) {
  return (
    <div className="flex flex-col gap-1.5">
      <div
        className="h-14 rounded-lg border border-line"
        style={{ background: `var(${varName})` }}
      />
      <span className="font-mono text-2xs text-fg-subtle">{name}</span>
    </div>
  )
}

/** Colours, type scale, radii and elevation. */
export function Foundations() {
  return (
    <Section
      id="foundations"
      title="Foundations"
      description="Semantic tokens only: every colour has a job. Status colours are reserved for state and always ship with a shape and a label."
    >
      <Specimen title="Surfaces (layered from the page background up)">
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-5">
          {SURFACES.map((s) => (
            <Swatch key={s} name={s} varName={`--c-${s}`} />
          ))}
        </div>
      </Specimen>
      <div className="grid gap-6 lg:grid-cols-2">
        <Specimen title="Text levels">
          <div className="flex flex-col gap-2">
            {TEXT.map((s) => (
              <p key={s} className="text-base" style={{ color: `var(--c-${s})` }}>
                {s}: Packets in flight between racks
              </p>
            ))}
          </div>
        </Specimen>
        <Specimen title="Accent and status">
          <div className="grid grid-cols-3 gap-4 sm:grid-cols-6">
            <Swatch name="accent" varName="--c-accent" />
            {STATUS.map((s) => (
              <Swatch key={s} name={s} varName={`--c-${s}-solid`} />
            ))}
          </div>
        </Specimen>
      </div>
      <Specimen title="Chart palette (categorical, fixed order, CVD-checked)">
        <div className="grid grid-cols-4 gap-4 sm:grid-cols-8">
          {CHART.map((i) => (
            <Swatch key={i} name={`chart-${i}`} varName={`--c-chart-${i}`} />
          ))}
        </div>
      </Specimen>
      <Specimen title="Type: Archivo (display at 112% width) and Martian Mono for addresses and identifiers">
        <div className="flex flex-col gap-3">
          <p className="text-4xl font-display text-fg">Infrastructure, at a glance</p>
          <p className="text-2xl font-display text-fg">Paris DC2, rack B07</p>
          <p className="text-lg text-fg">Section title, 17 px semibold</p>
          <p className="max-w-prose text-base text-fg-muted">
            Body text at 14 px. Short lines, calm contrast, tabular figures for every metric so
            columns of numbers line up: <span className="numeric">1,024.50</span>,{' '}
            <span className="numeric">98.7 %</span> and <span className="numeric">12.4 Gb/s</span>.
          </p>
          <p className="font-mono text-sm text-fg">203.0.113.42 2001:db8::/48 idt_4fK2…</p>
        </div>
      </Specimen>
      <Specimen title="Radii and elevation">
        <div className="flex flex-wrap gap-6">
          {(
            [
              'rounded-sm shadow-xs',
              'rounded-md shadow-sm',
              'rounded-lg shadow-md',
              'rounded-xl shadow-lg',
            ] as const
          ).map((c) => (
            <div
              key={c}
              className={`grid size-24 place-items-center border border-line bg-surface-2 ${c}`}
            >
              <span className="text-2xs text-fg-subtle">{c.split(' ')[0]}</span>
            </div>
          ))}
        </div>
      </Specimen>
    </Section>
  )
}
