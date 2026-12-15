import { countryFlag, countryName } from '../../lib/format'

/** Flag emoji with the localised country name for assistive tech. */
export function CountryFlag({ code, className }: { code: string; className?: string }) {
  const flag = countryFlag(code)
  if (!flag) return null
  return (
    <span role="img" aria-label={countryName(code)} title={countryName(code)} className={className}>
      {flag}
    </span>
  )
}
