"use client";

// The top of every contest page (except the review console): breadcrumb, title, status and
// dates, one main action, Share, a line of key facts with the entry rules and one row of tabs. See
// docs/redesign/layouts.md §2. Tabs on /contests/[code] switch with ?tab= (onTabChange keeps
// it client-side). Every tab, Statistics, Chat, Jury hub and Settings included, renders below this header.
import * as React from "react";
import { useState } from "react";
import Link from "next/link";
import { useQueryClient } from "@tanstack/react-query";
import { Check, ExternalLink, ShieldCheck, Share2, Upload, ChevronRight } from "lucide-react";
import { toast } from "sonner";
import { cn } from "cn";
import { useI18n } from "@/i18n/I18nContext";
import { approveContest, type Contest, type UserSession } from "@/lib/api";
import { getProjectMeta, getWikiInfo, getOnwikiPageLink } from "@/lib/wikis";
import { getTimeRemaining, lastDayTimer } from "@/lib/time";
import { Button, buttonVariants } from "@/components/ui/button";
import { StatusBadge, DateRange, contestPhase } from "@/components/feather/ui";
import { RuleChips } from "@/components/home/ContestCard";
import ShareContestDialog from "@/components/contests/ShareContestDialog";

export type ContestTab =
  | "communities" | "about" | "submissions" | "standings" | "people"
  | "stats" | "chat" | "jury" | "settings";


/** Contest rights as the backend's isUserOrganizer / isUserJuryOrOrganizer see them. */
export function contestRoles(contest?: Contest | null, me?: UserSession | null) {
  const signedIn = Boolean(me?.is_authenticated);
  const isAdmin = signedIn && (me!.role === "owner" || me!.role === "admin" || Boolean((me as any)?.is_owner || (me as any)?.is_admin));
  const isOwner = signedIn && (me!.role === "owner" || Boolean((me as any)?.is_owner));
  const name = me?.wiki_username?.trim().toLowerCase() || "";
  const same = (u?: string) => Boolean(name && u && u.trim().toLowerCase() === name);
  const isOrganizer =
    isAdmin ||
    (signedIn && Boolean(contest?.created_by_id && me?.user_id && contest.created_by_id === me.user_id)) ||
    same(contest?.created_by_username) ||
    Boolean(contest?.organizers?.some(same));
  const isJuryOrOrganizer = isOrganizer || Boolean(contest?.juries?.some(same));
  return { isOwner, isAdmin, isOrganizer, isJuryOrOrganizer };
}

/** Names listed per role in the header; the rest are behind "+N more" (People tab). */
const PEOPLE_SHOWN = 8;

export default function ContestShell({
  contest,
  me,
  active,
  onTabChange,
  showTabs = true,
  progress,
  participants,
  now,
  onSubmitPicker,
  menu,
  children,
}: {
  contest: Contest;
  me?: UserSession | null;
  active?: ContestTab;
  onTabChange?: (tab: ContestTab) => void;
  showTabs?: boolean;
  progress?: { reviewed: number; total: number } | null;
  participants?: number; // standings length, already loaded by the page
  now?: number; // shared clock (server render time on first paint) to avoid hydration mismatches
  onSubmitPicker?: () => void; // campaigns: open the community picker instead of /submit
  menu?: React.ReactNode; // extra actions after Share (e.g. Export on the dashboard)
  children: React.ReactNode;
}) {
  const { t, n, locale, convertDigits } = useI18n();
  const queryClient = useQueryClient();
  const [shareOpen, setShareOpen] = useState(false);
  const [approving, setApproving] = useState(false);
  const code = contest.code;
  const { isOwner, isOrganizer, isJuryOrOrganizer } = contestRoles(contest, me);
  const clock = now ?? Date.now();
  const phase = contestPhase(contest, clock);
  const time = getTimeRemaining(contest.start_date, contest.end_date, clock);
  const umbrella = Boolean(contest.is_umbrella);
  const open = phase === "active" || phase === "upcoming";

  // The last 24 hours count down by the second (the dashboard ticks `now`).
  const timer = phase === "active" ? lastDayTimer(contest.end_date, clock) : null;
  const timeText = timer
    ? t("feather-contest-time-left", convertDigits(timer))
    : phase === "active"
      ? t("feather-contest-days-left", n(time.diffDays))
      : phase === "upcoming"
      ? time.diffDays > 1
        ? t("feather-contest-starts-in-days", n(time.diffDays))
        : t("feather-contest-starts-in-today")
      : "";

  const approve = async () => {
    setApproving(true);
    try {
      await approveContest(code);
      toast.success(t("feather-admin-approved-success"));
      ["contest", "contests", "adminOverview"].forEach((k) =>
        queryClient.invalidateQueries({ queryKey: k === "contest" ? [k, code] : [k] })
      );
    } catch (err: any) {
      toast.error(err?.message || t("feather-admin-approve-failed"));
    } finally {
      setApproving(false);
    }
  };

  // Wiki / campaign pill
  const pMeta = getProjectMeta(contest.wiki_dbname);
  const wikiName = umbrella
    ? t("feather-campaign-badge")
    : t(`feather-project-${pMeta.id}`) || (locale === "bn" ? pMeta.nativeName : pMeta.name);
  const wikiHref = umbrella
    ? contest.onwiki_page_url ? getOnwikiPageLink(contest.onwiki_page_url, "https://meta.wikimedia.org") : ""
    : getOnwikiPageLink(contest.onwiki_page_url, contest.wiki_url || `https://${contest.wiki_dbname}.org`);

  const tabs: { id: ContestTab; label: string; show: boolean }[] = [
    { id: "communities", label: t("feather-campaign-tab-communities"), show: umbrella },
    { id: "about", label: t("feather-contest-tab-about"), show: true },
    { id: "submissions", label: t("feather-contest-tab-submissions"), show: true },
    { id: "standings", label: umbrella ? t("feather-campaign-tab-leaderboard") : t("feather-contest-tab-standings"), show: true },
    { id: "people", label: t("feather-contest-tab-people"), show: true },
    { id: "stats", label: t("feather-contest-tab-stats"), show: true },
    { id: "chat", label: t("feather-chat-title"), show: true },
    { id: "jury", label: t("feather-contest-action-jury-stats"), show: !umbrella && isJuryOrOrganizer },
    { id: "settings", label: t("feather-contest-tab-settings"), show: isOrganizer },
  ];

  // Phones get 44px tap targets; desktop keeps its compact controls.
  const tap = "flex-1 sm:flex-none max-sm:h-11";
  const submitButton = (primary: boolean) =>
    umbrella && onSubmitPicker ? (
      <Button variant={primary ? "default" : "outline"} onClick={onSubmitPicker} className={tap}>
        <Upload />
        {t("feather-campaign-submit-cta")}
      </Button>
    ) : (
      <Link href={`/contests/${code}/submit`} className={buttonVariants({ variant: primary ? "default" : "outline", className: tap })}>
        <Upload />
        {t("feather-contest-action-submit")}
      </Link>
    );

  const pending = contest.pending_articles || 0;
  const accepted = contest.accepted_articles || 0;
  const facts = [
    { label: t("feather-contest-submitted"), value: n(contest.total_articles || 0), tone: "text-foreground" },
    { label: t("feather-contest-accepted"), value: n(accepted), tone: accepted ? "text-success" : "text-foreground" },
    { label: t("feather-contest-pending"), value: n(pending), tone: pending ? "text-warning" : "text-foreground" },
    ...(participants != null ? [{ label: t("feather-contest-participants"), value: n(participants), tone: "text-foreground" }] : []),
  ];

  const reviewing = !umbrella && isJuryOrOrganizer && phase !== "pending" && phase !== "deleted";
  const canSubmit = open;

  return (
    <div className="mx-auto w-full max-w-7xl px-4 py-6 sm:px-6 lg:px-8">
      {/* Breadcrumb */}
      <nav aria-label={t("feather-breadcrumb")} className="mb-3 flex flex-wrap items-center gap-1 text-sm text-muted-foreground">
        <Link href="/" className="hover:text-foreground">{t("feather-nav-contests")}</Link>
        {contest.parent_contest_code && (
          <>
            <ChevronRight className="size-3.5 rtl:rotate-180" aria-hidden="true" />
            <Link href={`/contests/${contest.parent_contest_code}`} className="hover:text-foreground">
              {contest.parent_contest_name || contest.parent_contest_code}
            </Link>
          </>
        )}
      </nav>

      {/* Title + actions */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0 space-y-2">
          <h1 className="text-2xl font-semibold leading-tight break-words sm:text-3xl"><bdi>{contest.name}</bdi></h1>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-sm text-muted-foreground">
            <span className="flex items-center gap-2">
              <StatusBadge phase={phase} />
              {timeText && (
                <span role={timer ? "timer" : undefined} className={cn("font-medium tabular-nums", timer ? "text-warning" : "text-foreground")}>
                  {timeText}
                </span>
              )}
            </span>
            <DateRange start={contest.start_date} end={contest.end_date} tz={contest.wiki_tz || "UTC"} />
            {wikiHref ? (
              <a href={wikiHref} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1.5 hover:text-foreground">
                {!umbrella && <img src={pMeta.icon} alt="" className="size-4 object-contain" />}
                {wikiName}
                {contest.wiki_lang && !umbrella && <span className="uppercase text-xs">{contest.wiki_lang}</span>}
                <ExternalLink className="size-3 opacity-60" aria-hidden="true" />
              </a>
            ) : (
              <span>{wikiName}</span>
            )}
            {contest.parent_contest_code && contest.sub_contests && contest.sub_contests.length > 0 && (
              <span className="flex flex-wrap items-center gap-1">
                {t("feather-campaign-switch-community")}:
                {contest.sub_contests.map((s) => (
                  <Link
                    key={s.code}
                    href={`/contests/${s.code}`}
                    title={s.name.includes("???") ? getWikiInfo(s.wiki_dbname)?.nativeName || s.wiki_dbname : s.name}
                    className="rounded border border-border px-1.5 text-xs uppercase hover:bg-muted hover:text-foreground"
                  >
                    {s.wiki_lang || s.wiki_dbname}
                  </Link>
                ))}
              </span>
            )}
          </div>
        </div>

        <div className="flex shrink-0 flex-wrap items-center gap-2">
          {reviewing && (
            <Link href={`/contests/${code}/review`} className={buttonVariants({ className: tap })}>
              <ShieldCheck />
              {t("feather-contest-action-review")}
            </Link>
          )}
          {canSubmit && submitButton(!reviewing)}
          <Button variant="outline" size="icon" className="max-sm:size-11" onClick={() => setShareOpen(true)} title={t("feather-contest-share-btn")} aria-label={t("feather-contest-share-btn")}>
            <Share2 />
          </Button>
          {menu}
        </div>
      </div>

      {/* The description, two lines at most; the full text stays in the DOM for search engines.
          Shown on every tab so the header, and the tab bar under it, never change height
          when switching; on About the "more" link is hidden but keeps its space. */}
      {contest.description?.trim() && (
        <div className="mt-3 max-w-3xl">
          <p className="line-clamp-2 whitespace-pre-line break-words text-sm leading-relaxed text-muted-foreground">
            {contest.description}
          </p>
          <Link
            href={`/contests/${code}?tab=about`}
            scroll={false}
            aria-hidden={active === "about" || undefined}
            tabIndex={active === "about" ? -1 : undefined}
            onClick={(e) => {
              if (onTabChange) {
                e.preventDefault();
                onTabChange("about");
              }
            }}
            className={cn(
              "inline-flex min-h-11 items-center text-sm font-medium text-primary hover:underline underline-offset-2 sm:min-h-0 sm:mt-1",
              active === "about" && "invisible"
            )}
          >
            {t("feather-contest-description-more")}
          </Link>
        </div>
      )}

      {/* Key facts and entry rules: one wrapping line each, from data the page already has. */}
      <div className="mt-4 space-y-2.5">
        <dl className="flex flex-wrap items-baseline gap-x-5 gap-y-1.5 text-sm">
          {facts.map(({ label, value, tone }) => (
            <div key={label} className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">{label}</dt>
              <dd className={cn("font-semibold tabular-nums", tone)}>{value}</dd>
            </div>
          ))}
          {progress && progress.total > 0 && (
            <div className="flex items-baseline">
              <dt className="sr-only">{t("feather-contest-progress-title")}</dt>
              <dd className="text-muted-foreground tabular-nums">
                {t("feather-card-judged", n(Math.round((progress.reviewed / progress.total) * 100)))}
              </dd>
            </div>
          )}
        </dl>
        <RuleChips c={contest} />
        {/* Who runs the contest: organizers and juries, each name a link to their contest profile. */}
        {(["organizers", "juries"] as const).map((kind) => {
          const names = contest[kind] || [];
          if (names.length === 0) return null;
          const shown = names.slice(0, PEOPLE_SHOWN);
          return (
            <dl key={kind} className="flex flex-wrap items-baseline gap-x-1.5 gap-y-1 text-sm">
              <dt className="text-muted-foreground">
                {kind === "organizers"
                  ? t("feather-contest-organizers-label")
                  : contest.is_umbrella
                    ? t("feather-campaign-tab-organizers")
                    : t("feather-contest-tab-juries")}
              </dt>
              {shown.map((name, i) => (
                <dd key={name} className="font-medium">
                  <Link href={`/contests/${code}/users/${encodeURIComponent(name)}`} className="hover:underline">
                    <bdi>{name}</bdi>
                  </Link>
                  {i < shown.length - 1 || names.length > shown.length ? t("feather-list-separator") : null}
                </dd>
              ))}
              {names.length > shown.length && (
                <dd>
                  <Link href={`/contests/${code}?tab=people`} className="text-primary hover:underline">
                    {t("feather-contest-people-more", names.length - shown.length)}
                  </Link>
                </dd>
              )}
            </dl>
          );
        })}
      </div>

      {/* Pending approval */}
      {phase === "pending" && (
        <div className="mt-4 flex flex-col gap-3 rounded-lg border border-warning/30 bg-warning/10 p-3 text-sm sm:flex-row sm:items-center sm:justify-between">
          <p>{t("feather-contest-pending-approval-banner")}</p>
          {isOwner && (
            <Button size="sm" disabled={approving} onClick={approve} className="shrink-0">
              <Check />
              {t("feather-contest-pending-approval-action")}
            </Button>
          )}
        </div>
      )}

      {/* One row of tabs */}
      {showTabs && (
        <nav
          aria-label={t("feather-contest-sections")}
          className="no-scrollbar mt-5 -mx-4 overflow-x-auto border-b border-border px-4 sm:mx-0 sm:px-0 max-sm:[mask-image:linear-gradient(to_right,black_calc(100%-2.5rem),transparent)]"
        >
          {/* pe-10: the last tab can scroll clear of the fade */}
          <ul className="flex min-w-max gap-1 max-sm:pe-10">
            {tabs.filter((tab) => tab.show).map((tab) => {
              const href = `/contests/${code}?tab=${tab.id}`;
              const isActive = active === tab.id;
              return (
                <li key={tab.id}>
                  <Link
                    href={href}
                    scroll={false}
                    aria-current={isActive ? "page" : undefined}
                    onClick={(e) => {
                      if (onTabChange) {
                        e.preventDefault();
                        onTabChange(tab.id);
                      }
                    }}
                    className={cn(
                      "relative flex items-center px-3 py-2.5 max-sm:min-h-11 text-sm font-medium whitespace-nowrap transition-colors rounded-t-md",
                      "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
                      "after:absolute after:inset-x-3 after:-bottom-px after:h-0.5 after:rounded-full",
                      isActive ? "text-foreground after:bg-primary" : "text-muted-foreground hover:text-foreground"
                    )}
                  >
                    {tab.label}
                  </Link>
                </li>
              );
            })}
          </ul>
        </nav>
      )}

      {/* At least a screen tall: a shorter tab must not pull the page up when it replaces a longer one. */}
      <div className="mt-6 min-h-dvh">{children}</div>

      <ShareContestDialog contest={contest} code={code} open={shareOpen} onOpenChange={setShareOpen} />
    </div>
  );
}
