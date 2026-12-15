import { createQueryClient } from '@/api/queryClient'
import { notify } from '@/components/ui/toast'

/**
 * The application QueryClient. Failed mutations show an error toast unless
 * they opt out with `meta: { errorToast: false }`.
 */
export const queryClient = createQueryClient({ onMutationError: (error) => notify.error(error) })
