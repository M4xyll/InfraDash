import { clsx, type ClassValue } from 'clsx'
import { extendTailwindMerge } from 'tailwind-merge'

/**
 * tailwind-merge taught about InfraDash's custom text sizes so that
 * `cn('text-sm', 'text-2xs')` resolves correctly instead of keeping both.
 */
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      text: ['2xs', 'xs', 'sm', 'base', 'md', 'lg', 'xl', '2xl', '3xl', '4xl', '5xl'],
    },
    classGroups: {
      'font-family': ['font-display'],
    },
  },
})

/** Merges class names (clsx syntax) and resolves Tailwind conflicts. */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs))
}
