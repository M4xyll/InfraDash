/** Splits a list typed one entry per line (commas also separate); blanks dropped. */
export function parseStringList(text: string): string[] {
  return text
    .split(/[\n,]/)
    .map((s) => s.trim())
    .filter(Boolean)
}
