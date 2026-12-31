"use client";

// Home page contest entries, one shape per phase: a large card for running
// contests, a compact card for upcoming ones, and a one-line row for ended ones.
import * as React from "react";
import Link from "next/link";
import { CheckCircle2, FileText, Globe, Hourglass, Send, ShieldCheck, Trophy } from "lucide-react";
import type { Contest } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import { getProjectMeta, getWikiInfo } from "@/lib/wikis";
import { lastDayTimer } from "@/lib/time";
import { buttonVariants } from "@/components/ui/button";
import { MetaWikiLogoIcon } from "@/components/icons/CodexIcons";
import { LiveDot } from "@/components/feather/ui";

export type Phase = "running" | "upcoming" | "ended" | "pending";

const DAY = 86_400_000;

/** Where a contest is in its life, and how far along. */
export function contestTimeline(c: Contest, now = Date.now()) {
  const start = new Date(c.start_date).getTime();
  const end = new Date(c.end_date).getTime();
  const ended = c.status === "ended" || now >= end;
  let phase: Phase = "running";
  if (ended) phase = "ended";
  else if (c.status === "pending_approval" || c.status === "draft" || c.status === "rejected") phase = "pending";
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

/** The page's clock when it has one; otherwise the card ticks by itself: every second in the
 *  contest's last 24 hours, every minute before that, not at all once it has ended. */
function useCardClock(end: string, now?: number) {
  const [own, setOwn] = React.useState(() => Date.now());
  const clock = now ?? own;
  const ended = new Date(end).getTime() <= clock;
  const every = now != null || ended ? 0 : lastDayTimer(end, clock) ? 1000 : 60_000;
  React.useEffect(() => {
    if (!every) return;
    const id = setInterval(() => setOwn(Date.now()), every);
    return () => clearInterval(id);
  }, [every]);
  return clock;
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

/** The contest's entry rules as short chips; only the rules that are set. */
export function RuleChips({ c }: { c: Contest }) {
  const { t, n } = useI18n();
  const rules = [
    (c.min_words || 0) > 0 && t("feather-contest-min-words", n(c.min_words!)),
    (c.min_bytes || 0) > 0 && t("feather-contest-min-bytes", n(c.min_bytes!)),
    (c.min_refs || 0) > 0 && t("feather-card-min-refs", n(c.min_refs!)),
    (c.max_submissions_per_user || 0) > 0 && t("feather-card-max-per-user", n(c.max_submissions_per_user!)),
    c.rule_must_be_creator && t("feather-contest-rule-creator-badge"),
    c.rule_created_in_window && t("feather-create-rule-window"),
  ].filter(Boolean) as string[];
  if (c.is_umbrella) rules.push(t("feather-campaign-local-rules-custom"));
  return (
    <ul className="flex flex-wrap gap-1.5" aria-label={t("feather-contest-min-rules")}>
      {(rules.length ? rules : [t("feather-card-open-rules")]).map((r) => (
        <li key={r} className="rounded-md bg-muted/60 px-2 py-0.5 text-xs font-medium text-muted-foreground ring-1 ring-border/60">
          {r}
        </li>
      ))}
    </ul>
  );
}

/** Large card: a contest people can take part in right now. Campaign pages also use it
 *  for their community editions in every phase (AGENTS.md 5.H: one card, 1:1). */
export function RunningCard({ c, username, now, extra }: { c: Contest; username?: string; now?: number; extra?: React.ReactNode }) {
  const { t, n, locale, convertDigits } = useI18n();
  const { range, short } = useDates(c);
  const clock = useCardClock(c.end_date, now);
  const time = contestTimeline(c, clock);
  const isJury = !!username && (c.juries || []).includes(username);
  const running = time.phase === "running";
  const urgent = running && time.daysLeft <= 3;
  const timer = running ? lastDayTimer(c.end_date, clock) : null;
  const pill =
    time.phase === "ended"
      ? { text: t("feather-contest-status-ended"), tone: "bg-muted text-muted-foreground ring-border", live: false }
      : time.phase === "pending"
      ? { text: t(c.status === "draft" ? "feather-contest-status-draft" : "feather-contest-status-pending-approval"), tone: "bg-warning/10 text-warning ring-warning/25", live: false }
      : time.phase === "upcoming"
      ? { text: time.daysToStart <= 1 ? t("feather-contest-starts-in-today") : t("feather-contest-starts-in-days", n(time.daysToStart)), tone: "bg-info/10 text-info ring-info/25", live: false }
      : { text: timer ? t("feather-contest-time-left", convertDigits(timer)) : t("feather-contest-days-left", n(time.daysLeft)), tone: urgent ? "bg-warning/10 text-warning ring-warning/25" : "bg-success/10 text-success ring-success/25", live: true };

  const total = c.total_articles || 0;
  const accepted = c.accepted_articles || 0;
  const pending = c.pending_articles || 0;
  const rejected = Math.max(0, total - accepted - pending);
  const pct = (x: number) => (total ? (x / total) * 100 : 0);
  const judged = total ? Math.round(((total - pending) / total) * 100) : 0;

  const meta = getProjectMeta(c.wiki_dbname);
  const wikiName = c.is_umbrella
    ? t("feather-campaign-badge")
    : t(`feather-project-${meta.id}`) || (locale === "bn" ? meta.nativeName : meta.name);

  const action = c.is_umbrella
    ? { href: `/contests/${c.code}#communities`, label: t("feather-campaign-view-campaign"), Icon: Globe }
    : isJury
    ? { href: `/contests/${c.code}/review`, label: t("feather-contest-action-review"), Icon: ShieldCheck }
    : { href: `/contests/${c.code}/submit`, label: t("feather-contest-action-submit"), Icon: Send };

  const stats = [
    { label: t("feather-contest-submitted"), value: total, Icon: FileText, tone: "text-muted-foreground" },
    { label: t("feather-contest-accepted"), value: accepted, Icon: CheckCircle2, tone: accepted ? "text-success" : "text-muted-foreground" },
    { label: t("feather-contest-pending"), value: pending, Icon: Hourglass, tone: pending ? "text-warning" : "text-muted-foreground" },
  ];

  return (
    <article className="group relative flex flex-col gap-3 overflow-hidden rounded-xl bg-card bg-gradient-to-b from-foreground/[0.045] via-transparent to-background/50 p-4 ring-1 ring-border/70 shadow-sm inset-shadow-highlight transition-all duration-200 hover:-translate-y-0.5 hover:shadow-lg hover:ring-border [content-visibility:auto] [contain-intrinsic-size:auto_190px]">

      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2" title={`${getWikiInfo(c.wiki_dbname)?.englishName || meta.name} (${c.wiki_dbname})`}>
          <span className="grid h-7 w-7 shrink-0 place-items-center rounded-md bg-background ring-1 ring-border/70 shadow-xs inset-shadow-highlight">
            {c.is_umbrella ? (
              <MetaWikiLogoIcon className="h-4 w-4" />
            ) : (
              <img
                src={meta.icon}
                alt=""
                width={16}
                height={16}
                loading="lazy"
                decoding="async"
                className="h-4 w-4 object-contain"
                onError={(e) => {
                  e.currentTarget.src = "/icons/projects/wikipedia.svg";
                }}
              />
            )}
          </span>
          <span className="min-w-0 truncate text-xs text-muted-foreground">
            <span className="font-semibold text-foreground">{wikiName}</span>
            {!c.is_umbrella && c.wiki_lang && <span className="ms-1 uppercase text-[11px]">{c.wiki_lang}</span>}
            <span className="mx-1.5 text-border" aria-hidden="true">·</span>
            {range}
          </span>
        </div>
        <span className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1 ${pill.tone}`}>
          <LiveDot live={pill.live} />
          {/* The home page has no server clock: the seconds may differ for one tick. */}
          <span role={timer ? "timer" : undefined} className="tabular-nums" suppressHydrationWarning>{pill.text}</span>
        </span>
      </div>

      <div className="min-w-0 space-y-2">
        <h3 className="truncate text-[15px] font-semibold leading-snug tracking-tight text-foreground" title={c.name}>
          {/* The title link covers the card; the action buttons sit above it. */}
          <Link href={`/contests/${c.code}`} className="after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring">
            <bdi>{c.name}</bdi>
          </Link>
        </h3>
        <RuleChips c={c} />
      </div>

      <div className="mt-auto flex flex-wrap items-center justify-between gap-x-3 gap-y-2 border-t border-border/60 pt-3">
        <div className="flex min-w-0 items-center gap-3 text-xs text-muted-foreground">
          {stats.map((s) => (
            <span key={s.label} className="inline-flex items-center gap-1" title={s.label}>
              <s.Icon className={`h-3.5 w-3.5 shrink-0 ${s.tone}`} aria-hidden="true" />
              <strong className="font-semibold tabular-nums text-foreground">{n(s.value)}</strong>
              <span className="sr-only">{s.label}</span>
            </span>
          ))}
          {total > 0 && (
            <span className="inline-flex items-center gap-1.5" title={t("feather-card-judged", n(judged))}>
              <span className="flex h-1.5 w-12 overflow-hidden rounded-full bg-muted inset-shadow-well" aria-hidden="true">
                <span className="h-full bg-success" style={{ width: `${pct(accepted)}%` }} />
                <span className="h-full bg-destructive/70" style={{ width: `${pct(rejected)}%` }} />
              </span>
              <span className="tabular-nums">{n(judged)}%</span>
            </span>
          )}
        </div>
        <div className="relative z-10 flex items-center gap-1">
          {extra}
          <Link
            href={`/contests/${c.code}#standings`}
            className={buttonVariants({ variant: "ghost", size: "icon-sm" })}
            title={t("feather-contest-action-standings")}
            aria-label={t("feather-contest-action-standings")}
          >
            <Trophy className="h-4 w-4" />
          </Link>
          {/* Submissions are closed once a contest ends; its standings stay. */}
          {time.phase !== "ended" && (
            <Link href={action.href} className={buttonVariants({ size: "sm", className: "gap-1.5" })}>
              <action.Icon className="h-3.5 w-3.5" />
              {action.label}
            </Link>
          )}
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
        <bdi>{c.name}</bdi>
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
          <bdi>{c.name}</bdi>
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
