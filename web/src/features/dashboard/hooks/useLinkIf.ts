import { usePermission } from '@/lib/hooks/usePermission'

/** `path` when the caller may open it, otherwise undefined (render plain text). */
export function useLinkIf(permission: string, path: string): string | undefined {
  return usePermission(permission) ? path : undefined
}
