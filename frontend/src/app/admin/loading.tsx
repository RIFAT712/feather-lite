import React from "react";
import { Skeleton } from "@/components/ui/skeleton";

export default function AdminLoading() {
  return (
    <div className="container mx-auto max-w-7xl space-y-8 px-4 py-5 sm:px-6 sm:py-6 lg:px-8">
      <div className="space-y-3">
        <div className="flex flex-col gap-4 border-b border-border pb-5 sm:flex-row sm:items-end sm:justify-between">
          <Skeleton className="h-9 w-56 rounded-md" />
          <Skeleton className="h-8 w-36 rounded-md" />
        </div>
        <Skeleton className="h-4 w-96 max-w-full rounded" />
      </div>

      <div className="space-y-3">
        <Skeleton className="h-6 w-32 rounded" />
        <div className="flex flex-col gap-2 sm:flex-row">
          <Skeleton className="h-8 w-full rounded-md sm:w-80" />
          <Skeleton className="h-8 w-32 rounded-md" />
        </div>
        <div className="divide-y divide-border rounded-lg border border-border bg-card">
          {[1, 2, 3, 4, 5, 6].map((i) => (
            <div key={i} className="flex items-center gap-4 p-3">
              <Skeleton className="h-4 flex-1 rounded" />
              <Skeleton className="hidden h-4 w-28 rounded sm:block" />
              <Skeleton className="h-5 w-16 rounded-full" />
              <Skeleton className="hidden h-4 w-24 rounded md:block" />
              <Skeleton className="size-8 rounded-md" />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
