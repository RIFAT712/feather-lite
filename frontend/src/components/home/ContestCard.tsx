"use client";

// Home page contest entries, one shape per phase: a large card for running
// contests, a compact card for upcoming ones, and a one-line row for ended ones.
import Link from "next/link";
import { CalendarDays, CheckCircle2, FileText, Globe, Send, ShieldCheck, Trophy } from "lucide-react";
import type { Contest } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import { getProjectMeta, getWikiInfo } from "@/lib/wikis";
import { buttonVariants } from "@/components/ui/button";
import { MetaWikiLogoIcon } from "@/components/icons/CodexIcons";

export type Phase = "running" | "upcoming" | "ended" | "pending";

const DAY = 86_400_000;

/** Where a contest is in its life, and how far along. */
export function contestTimeline(c: Contest, now = Date.now()) {
  const start = new Date(c.start_date).getTime();
  const end = new Date(c.end_date).getTime();
  const ended = c.status === "ended" || now >= end;
  let phase: Phase = "running";
  if (ended) phase = "ended";
  else if (c.status === "pending_approval" || c.status === "draft") phase = "pending";
  else if (now < start) phase = "upcoming";
  const percent = Math.min(100, Math.max(0, Math.round(((now - start) / Math.max(1, end - start)) * 100)));
  return {
    phase,
    percent: phase === "ended" ? 100 : phase === "running" ? percent : 0,
    daysLeft: Math.ceil(Math.max(0, end - now) / DAY),
    daysToStart: Math.ceil(Math.max(0, start - now) / DAY),
    hoursToStart: Math.floor(Math.max(0, start - now) / 3_600_000),
  };
}

/** Project logo, name and language: the wiki a contest runs on. */
function WikiTag({ c }: { c: Contest }) {
  const { t, locale } = useI18n();
  if (c.is_umbrella) {
    return (
      <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground min-w-0">
        <MetaWikiLogoIcon className="h-4 w-4 shrink-0" />
        <span className="truncate">{t("feather-campaign-badge")}</span>
      </span>
    );
  }
  const meta = getProjectMeta(c.wiki_dbname);
  const name = t(`feather-project-${meta.id}`) || (locale === "bn" ? meta.nativeName : meta.name);
  return (
    <span
      className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground min-w-0"
      title={`${getWikiInfo(c.wiki_dbname)?.englishName || meta.name} (${c.wiki_dbname})`}
    >
      <img
        src={meta.icon}
        alt=""
        width={16}
        height={16}
        loading="lazy"
        decoding="async"
        className="h-4 w-4 object-contain shrink-0"
        onError={(e) => {
          e.currentTarget.src = "/icons/projects/wikipedia.svg";
        }}
      />
      <span className="truncate">{name}</span>
      {c.wiki_lang && <span className="uppercase text-[11px] text-muted-foreground/80">{c.wiki_lang}</span>}
    </span>
  );
}

function useDates(c: Contest) {
  const { formatDate } = useI18n();
  const tz = c.wiki_tz || "UTC";
  const short = (d: string) => formatDate(d, { month: "short", day: "numeric", timeZone: tz });
  return { short, range: `${short(c.start_date)} – ${short(c.end_date)}` };
}

/** Large card: a contest people can take part in right now. */
export function RunningCard({ c, username }: { c: Contest; username?: string }) {
  const { t, n } = useI18n();
  const { range } = useDates(c);
  const time = contestTimeline(c);
  const isJury = !!username && (c.juries || []).includes(username);
  const urgent = time.daysLeft <= 3;

  const action = c.is_umbrella
    ? { href: `/contests/${c.code}#communities`, label: t("feather-campaign-view-campaign"), Icon: Globe }
    : isJury
    ? { href: `/contests/${c.code}/review`, label: t("feather-contest-action-review"), Icon: ShieldCheck }
    : { href: `/contests/${c.code}/submit`, label: t("feather-contest-action-submit"), Icon: Send };

  return (
    <article className="group relative flex flex-col gap-4 rounded-xl bg-card p-5 ring-1 ring-border/70 shadow-sm transition-shadow hover:shadow-md [content-visibility:auto] [contain-intrinsic-size:auto_240px]">
      <div className="flex items-center justify-between gap-3">
        <WikiTag c={c} />
        <span className="inline-flex items-center gap-1 text-xs text-muted-foreground whitespace-nowrap">
          <CalendarDays className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          {range}
        </span>
      </div>

      <div className="space-y-1.5">
        <h3 className="text-base font-semibold leading-snug tracking-tight text-foreground line-clamp-2 break-words">
          {/* The title link covers the card; the action buttons sit above it. */}
          <Link href={`/contests/${c.code}`} className="after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring">
            {c.name}
          </Link>
        </h3>
        <p className="text-sm text-muted-foreground line-clamp-2 break-words min-h-[2.5rem]">
          {c.description || t("feather-contest-no-desc")}
        </p>
      </div>

      <div className="space-y-1.5">
        <div className="flex items-center justify-between text-xs">
          <span className={urgent ? "font-medium text-warning" : "font-medium text-foreground"}>
            {time.daysLeft <= 0 ? t("feather-contest-today-end") : t("feather-contest-days-left", n(time.daysLeft))}
          </span>
          <span className="tabular-nums text-muted-foreground">{t("feather-time-elapsed", n(time.percent))}</span>
        </div>
        <div className="h-1.5 w-full rounded-full bg-muted inset-shadow-well overflow-hidden">
          <div className={`h-full rounded-full ${urgent ? "bg-warning" : "bg-primary"}`} style={{ width: `${time.percent}%` }} />
        </div>
      </div>

      <div className="mt-auto flex flex-wrap items-center justify-between gap-3 border-t border-border/60 pt-4">
        <div className="flex items-center gap-4 text-xs text-muted-foreground">
          <span className="inline-flex items-center gap-1.5" title={t("feather-contest-submitted")}>
            <FileText className="h-3.5 w-3.5" aria-hidden="true" />
            <strong className="font-semibold text-foreground tabular-nums">{n(c.total_articles || 0)}</strong>
            {t("feather-contest-submitted")}
          </span>
          <span className="inline-flex items-center gap-1.5" title={t("feather-contest-accepted")}>
            <CheckCircle2 className={`h-3.5 w-3.5 ${(c.accepted_articles || 0) > 0 ? "text-success" : ""}`} aria-hidden="true" />
            <strong className="font-semibold text-foreground tabular-nums">{n(c.accepted_articles || 0)}</strong>
            {t("feather-contest-accepted")}
          </span>
        </div>
        <div className="relative z-10 flex items-center gap-1.5">
          <Link
            href={`/contests/${c.code}#standings`}
            className={buttonVariants({ variant: "ghost", size: "icon-sm" })}
            title={t("feather-contest-action-standings")}
            aria-label={t("feather-contest-action-standings")}
          >
            <Trophy className="h-4 w-4" />
          </Link>
          <Link href={action.href} className={buttonVariants({ size: "sm", className: "gap-1.5" })}>
            <action.Icon className="h-3.5 w-3.5" />
            {action.label}
          </Link>
        </div>
      </div>
    </article>
  );
}

/** Compact card: starts later, or is waiting for approval. */
export function UpcomingCard({ c }: { c: Contest }) {
  const { t, n } = useI18n();
  const { short } = useDates(c);
  const time = contestTimeline(c);
  const when =
    time.phase === "pending"
      ? t(c.status === "draft" ? "feather-contest-status-draft" : "feather-contest-status-pending-approval")
      : time.daysToStart <= 1
      ? time.hoursToStart > 0
        ? t("feather-contest-starts-in-hours", n(time.hoursToStart))
        : t("feather-contest-starts-in-today")
      : t("feather-contest-starts-in-days", n(time.daysToStart));

  return (
    <Link
      href={`/contests/${c.code}`}
      className="group flex flex-col gap-2 rounded-xl bg-card p-4 ring-1 ring-border/70 shadow-xs transition-shadow hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <WikiTag c={c} />
      <span className="text-sm font-semibold leading-snug text-foreground line-clamp-2 break-words group-hover:underline underline-offset-2">
        {c.name}
      </span>
      <span className="mt-auto flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className={time.phase === "pending" ? "font-medium text-warning" : "font-medium text-foreground"}>{when}</span>
        <span className="text-muted-foreground tabular-nums">{short(c.start_date)}</span>
      </span>
    </Link>
  );
}

/** One line: an ended contest and a way to its results. */
export function EndedRow({ c }: { c: Contest }) {
  const { t, n } = useI18n();
  const { short } = useDates(c);
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3">
      <div className="min-w-0 flex-1 basis-60">
        <Link href={`/contests/${c.code}`} className="block text-sm font-medium text-foreground hover:underline underline-offset-2 truncate">
          {c.name}
        </Link>
        <div className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5">
          <WikiTag c={c} />
          <span className="text-xs text-muted-foreground">{t("feather-home-ended-on", short(c.end_date))}</span>
        </div>
      </div>
      <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground" title={t("feather-contest-accepted")}>
        <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
        <strong className="font-semibold text-foreground tabular-nums">{n(c.accepted_articles || 0)}</strong>
        {t("feather-contest-accepted")}
      </span>
      <Link href={`/contests/${c.code}#standings`} className={buttonVariants({ variant: "outline", size: "sm", className: "gap-1.5" })}>
        <Trophy className="h-3.5 w-3.5" />
        {t("feather-contest-action-standings")}
      </Link>
    </li>
  );
}
