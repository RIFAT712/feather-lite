"use client";

// Shared Feather building blocks. Colours come only from theme tokens (globals.css),
// so they follow the selected palette and light/dark mode.
import * as React from "react";
import type { LucideIcon } from "lucide-react";
import { cn } from "cn";
import { Badge } from "@/components/ui/badge";
import { useI18n } from "@/i18n/I18nContext";
import { formatLocaleDateRange } from "@/i18n/numbers";
import { getTimeRemaining } from "@/lib/time";

export type ContestPhase = "active" | "upcoming" | "ended" | "pending" | "draft" | "rejected" | "deleted";

/** One rule for every page: what phase a contest is in right now. */
export function contestPhase(
  c: { status?: string; start_date: string; end_date: string },
  now: number = Date.now()
): ContestPhase {
  const s = c.status;
  if (s === "pending_approval") return "pending";
  if (s === "draft" || s === "rejected" || s === "deleted") return s;
  const time = getTimeRemaining(c.start_date, c.end_date, now);
  if (s === "ended" || time.isEnded) return "ended";
  return time.notStarted ? "upcoming" : "active";
}

const PHASE: Record<ContestPhase, { key: string; variant: "success" | "info" | "muted" | "warning" | "destructive" }> = {
  active: { key: "feather-contest-status-active", variant: "success" },
  upcoming: { key: "feather-contest-status-upcoming", variant: "info" },
  ended: { key: "feather-contest-status-ended", variant: "muted" },
  pending: { key: "feather-contest-status-pending-approval", variant: "warning" },
  draft: { key: "feather-contest-status-draft", variant: "muted" },
  rejected: { key: "feather-admin-status-rejected", variant: "destructive" },
  deleted: { key: "feather-admin-status-deleted", variant: "destructive" },
};

/** The one "live" signal: a dot in the text colour that pings, still when reduced motion is on. */
export function LiveDot({ live = true, className }: { live?: boolean; className?: string }) {
  return (
    <span className={cn("relative flex size-1.5 shrink-0", className)} aria-hidden="true">
      {live && <span className="absolute inline-flex size-full animate-ping rounded-full bg-current opacity-60 motion-reduce:hidden" />}
      <span className="relative inline-flex size-1.5 rounded-full bg-current" />
    </span>
  );
}

export function StatusBadge({ phase, className }: { phase: ContestPhase; className?: string }) {
  const { t } = useI18n();
  const { key, variant } = PHASE[phase];
  return (
    <Badge variant={variant} className={cn("gap-1.5", className)}>
      <LiveDot live={phase === "active"} />
      {t(key)}
    </Badge>
  );
}

/** "Oct 13 – Dec 13, 2026" in the contest's wiki time zone, localized digits. */
export function DateRange({ start, end, tz = "UTC", className }: { start: string; end: string; tz?: string; className?: string }) {
  const { locale } = useI18n();
  return (
    <time dateTime={start} className={cn("tabular-nums", className)}>
      {formatLocaleDateRange(start, end, locale, tz)}
    </time>
  );
}

export function PageHeader({
  title,
  description,
  actions,
  children,
  className,
}: {
  title: React.ReactNode;
  description?: React.ReactNode;
  actions?: React.ReactNode;
  children?: React.ReactNode; // meta row under the title (badges, dates)
  className?: string;
}) {
  return (
    <header className={cn("flex flex-col gap-4 border-b border-border pb-5 sm:flex-row sm:items-end sm:justify-between", className)}>
      <div className="min-w-0 space-y-1.5">
        {children && <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">{children}</div>}
        <h1 className="text-2xl font-semibold break-words sm:text-3xl">{title}</h1>
        {description && <p className="max-w-prose text-[0.95rem] text-muted-foreground">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </header>
  );
}

export function StatCard({
  label,
  value,
  hint,
  icon: Icon,
  className,
}: {
  label: React.ReactNode;
  value: React.ReactNode;
  hint?: React.ReactNode;
  icon?: LucideIcon;
  className?: string;
}) {
  return (
    <div className={cn("rounded-lg border border-border bg-card p-4", className)}>
      <div className="flex items-center gap-1.5 text-sm text-muted-foreground">
        {Icon && <Icon className="size-4" aria-hidden="true" />}
        {label}
      </div>
      <div className="mt-1 text-2xl font-semibold tabular-nums">{value}</div>
      {hint && <div className="mt-0.5 text-xs text-muted-foreground">{hint}</div>}
    </div>
  );
}

export function EmptyState({
  icon: Icon,
  illustration,
  title,
  description,
  action,
  className,
}: {
  icon?: LucideIcon;
  illustration?: React.ReactNode; // a scene from ./illustrations, shown instead of the icon
  title: React.ReactNode;
  description?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("flex flex-col items-center gap-2 rounded-lg border border-dashed border-border px-6 py-10 text-center", className)}>
      {illustration && <div className="mb-2 flex justify-center">{illustration}</div>}
      {!illustration && Icon && <Icon className="size-8 text-muted-foreground" aria-hidden="true" />}
      <p className="font-medium">{title}</p>
      {description && <p className="max-w-sm text-sm text-muted-foreground">{description}</p>}
      {action && <div className="mt-2">{action}</div>}
    </div>
  );
}

export function ProgressBar({ value, label, className }: { value: number; label?: string; className?: string }) {
  const v = Math.min(100, Math.max(0, value));
  return (
    <div
      role="progressbar"
      aria-valuenow={Math.round(v)}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-label={label}
      className={cn("h-1.5 w-full overflow-hidden rounded-full bg-muted", className)}
    >
      <div className="h-full rounded-full bg-primary transition-[width] duration-500" style={{ width: `${v}%` }} />
    </div>
  );
}

/** Section title: an icon in a ring, the heading, then a dotted rule to the edge. */
export function SectionHeading({ id, icon: Icon, title, className }: { id?: string; icon: LucideIcon; title: string; className?: string }) {
  return (
    <div className={cn("flex items-center gap-3", className)}>
      <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-card text-muted-foreground ring-1 ring-border shadow-xs" aria-hidden="true">
        <Icon className="size-4" />
      </span>
      <h2 id={id} className="text-lg font-semibold tracking-tight text-foreground">
        {title}
      </h2>
      <span className="flex-1 border-t-2 border-dotted border-border" aria-hidden="true" />
    </div>
  );
}
