import type { ReactNode } from 'react'

/** Label over a value, inside a <dl>. */
export function InlineStat({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className="text-xs text-fg-subtle">{label}</dt>
      <dd className="text-md font-medium text-fg">{children}</dd>
    </div>
  )
}
