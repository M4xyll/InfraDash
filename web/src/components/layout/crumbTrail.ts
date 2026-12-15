/** One crumb of the top bar. An empty `to` renders as plain text. */
export interface TopbarCrumb {
  id: string
  label: string
  to: string
}

/**
 * Crumbs a page adds while mounted: appended after the route crumbs, or
 * replacing the page's own route crumb when the page knows a better trail
 * (an asset page shows "Servers › host › vm" instead of "Asset › vm").
 */
export interface DynamicCrumbs {
  crumbs: readonly { label: string; to?: string }[]
  replaceRouteCrumb: boolean
}

/** Route crumbs (outermost first) merged with the page's dynamic crumbs. */
export function mergeCrumbs(
  route: readonly TopbarCrumb[],
  dynamic: DynamicCrumbs | null,
): TopbarCrumb[] {
  if (!dynamic || dynamic.crumbs.length === 0) return [...route]
  const base = dynamic.replaceRouteCrumb ? route.slice(0, -1) : route
  return [
    ...base,
    ...dynamic.crumbs.map((c, i) => ({ id: `dynamic-${i}`, label: c.label, to: c.to ?? '' })),
  ]
}
