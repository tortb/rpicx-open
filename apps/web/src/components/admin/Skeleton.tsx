interface SkeletonProps {
  className?: string;
}

export function Skeleton({ className = "" }: SkeletonProps) {
  // 与前台保持一致：统一使用全局 skeleton-shimmer 动画
  return <div className={`skeleton-shimmer rounded-md ${className}`} />;
}

export function SkeletonText({ lines = 3, className = "" }: { lines?: number; className?: string }) {
  return (
    <div className={`space-y-2 ${className}`}>
      {Array.from({ length: lines }).map((_, i) => (
        <Skeleton key={i} className={`h-3 ${i === lines - 1 ? "w-2/3" : "w-full"}`} />
      ))}
    </div>
  );
}

export function SkeletonCard({ className = "" }: SkeletonProps) {
  return (
    <div className={`rounded-xl border border-line bg-surface-raised p-5 ${className}`}>
      <Skeleton className="h-3 w-20" />
      <Skeleton className="mt-4 h-8 w-28" />
      <Skeleton className="mt-4 h-3 w-full" />
    </div>
  );
}
