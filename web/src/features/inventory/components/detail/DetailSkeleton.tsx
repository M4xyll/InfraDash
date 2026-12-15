import { Skeleton, SkeletonText } from '@/components/ui/Skeleton'

/** Placeholder of the asset page shaped like the loaded layout (no layout shift). */
export function DetailSkeleton() {
  return (
    <div aria-busy className="flex flex-col gap-5">
      <div className="flex flex-col gap-3 pb-5">
        <Skeleton className="h-3 w-48" />
        <div className="flex items-center gap-3">
          <Skeleton className="size-10 rounded-md" />
          <div className="flex flex-col gap-2">
            <Skeleton className="h-6 w-56" />
            <Skeleton className="h-3 w-72" />
          </div>
        </div>
      </div>
      <Skeleton className="h-9 w-full max-w-xl" />
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-3">
        <div className="flex flex-col gap-4 xl:col-span-2">
          <Skeleton className="h-64 rounded-lg" />
          <div className="panel p-4">
            <SkeletonText lines={5} />
          </div>
        </div>
        <div className="flex flex-col gap-4">
          <Skeleton className="h-36 rounded-lg" />
          <Skeleton className="h-36 rounded-lg" />
        </div>
      </div>
    </div>
  )
}
