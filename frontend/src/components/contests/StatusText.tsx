"use client";

import { useI18n } from "@/i18n/I18nContext";

const DOT: Record<string, string> = {
  accepted: "bg-success",
  pending: "bg-warning",
  rejected: "bg-destructive",
  validation_failed: "bg-destructive",
  skipped: "bg-muted-foreground",
};

const KEY: Record<string, string> = {
  accepted: "feather-contest-filter-accepted",
  pending: "feather-contest-filter-pending",
  rejected: "feather-contest-filter-rejected",
  validation_failed: "feather-contest-filter-failed",
  skipped: "feather-review-status-skipped",
};

/** An article or review status as a small colored dot and its name. */
export default function StatusText({ status }: { status: string }) {
  const { t } = useI18n();
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
      <span className={`h-1.5 w-1.5 shrink-0 rounded-full ${DOT[status] || "bg-muted-foreground"}`} aria-hidden="true" />
      {KEY[status] ? t(KEY[status]) : status}
    </span>
  );
}
