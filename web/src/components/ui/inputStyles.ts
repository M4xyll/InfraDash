/** Shared look of text-like controls (Input, Textarea, Select trigger, Combobox trigger). */
export const controlBase =
  'w-full rounded-md border border-line bg-surface-inset text-fg shadow-xs ' +
  'transition-[border-color,box-shadow,background-color] duration-150 ' +
  'placeholder:text-fg-faint hover:border-line-strong ' +
  'focus-visible:border-accent focus-visible:outline-none focus-visible:ring-3 focus-visible:ring-accent/20 ' +
  'aria-invalid:border-down/70 aria-invalid:focus-visible:ring-down/20 ' +
  'disabled:cursor-not-allowed disabled:opacity-60 read-only:bg-surface-2'

export const controlSizes = {
  sm: 'h-7 px-2 text-sm',
  md: 'h-8 px-2.5 text-sm',
  lg: 'h-10 px-3 text-base',
} as const

export type ControlSize = keyof typeof controlSizes
