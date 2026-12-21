"use client";

import { useState, useRef, useMemo, useCallback, useEffect, useLayoutEffect, type ReactNode } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useWindowVirtualizer } from "@tanstack/react-virtual";
import {
  fetchContestUserProfile,
  fetchArticles,
  fetchMe,
  ContestUserProfile,
  ContestUserSubmission,
} from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import { ReviewJury, ReviewComment } from "@/components/contests/ArticleReviewNote";
import StatusText from "@/components/contests/StatusText";
import type { LucideIcon } from "lucide-react";
import {
  ArrowLeft,
  CheckCircle2,
  Clock,
  ExternalLink,
  FileText,
  Gavel,
  HardDrive,
  MessageSquare,
  RefreshCw,
  Search,
  Trophy,
  Type,
  User,
  XCircle,
} from "lucide-react";
import { SectionHeading } from "@/components/feather/ui";
import { cn } from "cn";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import UserBadge from "@/components/users/UserBadge";
import ArticleDiscussionModal from "@/components/contests/ArticleDiscussionModal";

interface ContestUserProfileClientProps {
  code: string;
  username: string;
  initialProfile?: ContestUserProfile | null;
}

type StatusFilter = "all" | "accepted" | "pending" | "rejected";

/**
 * Table rows virtualized against the page scroll (no inner scroll box). The
 * rows' offset from the top of the page is measured on every render, so
 * content above the table may change height.
 */
function WindowRows({
  count,
  colSpan,
  estimate,
  rowKey,
  onNearEnd,
  children,
}: {
  count: number;
  colSpan: number;
  estimate: number;
  rowKey: (i: number) => string | number;
  onNearEnd?: () => void;
  children: (i: number) => ReactNode;
}) {
  const ref = useRef<HTMLTableSectionElement>(null);
  const [margin, setMargin] = useState(0);
  useLayoutEffect(() => {
    const top = (ref.current?.getBoundingClientRect().top ?? 0) + window.scrollY;
    if (Math.abs(top - margin) > 1) setMargin(top);
  });
  const v = useWindowVirtualizer({ count, estimateSize: () => estimate, overscan: 8, scrollMargin: margin, getItemKey: rowKey });
  const items = v.getVirtualItems();
  const last = items[items.length - 1];
  useEffect(() => {
    if (last && last.index >= count - 8) onNearEnd?.();
  }, [last, count, onNearEnd]);
  const top = items.length ? items[0].start - margin : 0;
  const bottom = last ? v.getTotalSize() - (last.end - margin) : 0;
  return (
    <tbody ref={ref} className="divide-y divide-border/60">
      {top > 0 && (
        <tr aria-hidden="true" style={{ height: top }}>
          <td colSpan={colSpan} className="p-0" />
        </tr>
      )}
      {items.map((it) => (
        <tr key={it.key} data-index={it.index} ref={v.measureElement} className="align-top">
          {children(it.index)}
        </tr>
      ))}
      {bottom > 0 && (
        <tr aria-hidden="true" style={{ height: bottom }}>
          <td colSpan={colSpan} className="p-0" />
        </tr>
      )}
    </tbody>
  );
}

const th = "px-4 py-2.5 text-xs font-medium text-muted-foreground whitespace-nowrap";
const td = "px-4 py-3";

export default function ContestUserProfileClient({ code, username, initialProfile }: ContestUserProfileClientProps) {
  const { t, n, formatDate } = useI18n();

  const [status, setStatus] = useState<StatusFilter>("all");
  const [submissionSearch, setSubmissionSearch] = useState("");
  const [reviewSearch, setReviewSearch] = useState("");
  const [discussionArticle, setDiscussionArticle] = useState<any | null>(null);
  const [extra, setExtra] = useState<ContestUserSubmission[]>([]);
  const [cursor, setCursor] = useState<number | undefined>(undefined);
  const [hasMore, setHasMore] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);

  const { data: me } = useQuery({ queryKey: ["me"], queryFn: fetchMe });
  const { data: profile, isLoading, error, refetch } = useQuery<ContestUserProfile>({
    queryKey: ["contestUserProfile", code, username],
    queryFn: () => fetchContestUserProfile(code, username),
    initialData: initialProfile || undefined,
    staleTime: 60 * 1000,
    enabled: !!code && !!username,
  });

  const firstBatch = useMemo(
    () => (profile?.submissions || []).filter((s) => s.status !== "validation_failed"),
    [profile?.submissions]
  );
  const totalSubmissions = profile?.standing?.submitted_count ?? firstBatch.length;

  // The profile brings the newest 100 submissions; older ones load by cursor.
  useEffect(() => {
    setExtra([]);
    const lastSub = profile?.submissions?.[profile.submissions.length - 1];
    setCursor(lastSub?.id);
    setHasMore(!!lastSub && totalSubmissions > (profile?.submissions.length ?? 0));
  }, [profile?.submissions, totalSubmissions]);

  const loadMore = useCallback(async () => {
    if (!cursor || loadingMore || !hasMore) return;
    setLoadingMore(true);
    try {
      const res = await fetchArticles(code, cursor, undefined, 50, undefined, username);
      const mapped: ContestUserSubmission[] = res.items
        .filter((a: any) => a.status !== "validation_failed")
        .map((a: any) => ({
          id: a.id,
          title: a.title,
          status: a.status,
          validation_error: a.validation_error || "",
          word_count: a.word_count || 0,
          byte_count: a.byte_count || 0,
          submitted_at: a.submitted_at || "",
          re_review_requested: a.re_review_requested,
          re_review_note: a.re_review_note,
          re_reviewed_at: a.re_reviewed_at,
          reviews: (a.reviews || []).map((r: any) => ({
            jury: r.reviewer_username || r.jury || "",
            decision: r.status || "",
            comment: r.comment || "",
            reviewed_at: r.timestamp || r.reviewed_at || "",
          })),
        }));
      setExtra((prev) => [...prev, ...mapped]);
      setCursor(res.next_cursor);
      setHasMore(res.has_more);
    } catch {
      setHasMore(false);
    } finally {
      setLoadingMore(false);
    }
  }, [code, cursor, loadingMore, hasMore, username]);

  const submissions = useMemo(() => {
    const q = submissionSearch.toLowerCase().trim();
    return [...firstBatch, ...extra].filter(
      (s) => (status === "all" || s.status === status) && (!q || s.title.toLowerCase().includes(q))
    );
  }, [firstBatch, extra, status, submissionSearch]);

  const reviews = useMemo(() => {
    const q = reviewSearch.toLowerCase().trim();
    return (profile?.reviews || []).filter(
      (r) => !q || r.article_title.toLowerCase().includes(q) || r.submitter.toLowerCase().includes(q)
    );
  }, [profile?.reviews, reviewSearch]);

  if (isLoading) {
    return (
      <div className="mx-auto grid max-w-7xl gap-6 px-4 py-10 sm:px-6 lg:grid-cols-[18rem_1fr] lg:px-8" aria-busy="true">
        <div className="h-80 animate-pulse rounded-xl bg-muted" />
        <div className="h-80 animate-pulse rounded-xl bg-muted" />
      </div>
    );
  }

  if (error || !profile) {
    return (
      <div className="mx-auto max-w-6xl px-4 py-20 text-center sm:px-8">
        <h1 className="text-xl font-semibold">{t("feather-profile-not-found")}</h1>
        <p className="mt-2 text-sm text-muted-foreground">{t("feather-profile-not-found-contest-desc", username)}</p>
        <div className="mt-6 flex justify-center gap-4 text-sm">
          <Link href={`/contests/${code}`} className="hover:underline">
            {t("feather-profile-back-contest")}
          </Link>
          <Link href={`/users/${encodeURIComponent(username)}`} className="hover:underline">
            {t("feather-profile-all-contests")}
          </Link>
        </div>
      </div>
    );
  }

  const isViewingSelf =
    !!me?.wiki_username && me.wiki_username.trim().toLowerCase() === username.trim().toLowerCase();
  const isJuryOrOrganizer = Boolean(me?.role === "owner" || profile.is_contest_organizer || profile.is_contest_jury);

  // Words or bytes, following how the contest is ranked.
  const isWordBased = Boolean(profile.rank_by_words || ((profile.min_words ?? 0) > 0 && (profile.min_bytes ?? 0) === 0));
  const isByteBased = Boolean(!profile.rank_by_words && (profile.min_bytes ?? 0) > 0 && (profile.min_words ?? 0) === 0);
  const showWords = !isByteBased;
  const showBytes = !isWordBased;

  const count = (s: string) => firstBatch.filter((x) => x.status === s).length;
  const accepted = profile.standing?.accepted_count ?? count("accepted");
  const pending = profile.standing?.pending_count ?? count("pending");
  const rejected = profile.standing?.rejected_count ?? count("rejected");
  const words = profile.standing?.total_words ?? firstBatch.filter((s) => s.status === "accepted").reduce((a, s) => a + s.word_count, 0);
  const bytes = profile.standing?.total_bytes ?? firstBatch.filter((s) => s.status === "accepted").reduce((a, s) => a + s.byte_count, 0);
  const wiki = profile.wiki_url || "https://bn.wikipedia.org";
  const date = (iso: string) => (iso ? formatDate(iso, { timeZone: "UTC", day: "numeric", month: "short", year: "numeric" }) : "—");

  const stats: [LucideIcon, string, string][] = [
    [Trophy, t("feather-profile-rank"), profile.standing ? `#${n(profile.standing.rank)}` : "—"],
    [FileText, t("feather-profile-stat-submitted"), n(totalSubmissions)],
    [CheckCircle2, t("feather-profile-stat-accepted"), n(accepted)],
    [Clock, t("feather-profile-stat-pending"), n(pending)],
    [XCircle, t("feather-profile-stat-rejected"), n(rejected)],
    showWords ? [Type, t("feather-profile-stat-words"), n(words)] : [HardDrive, t("feather-profile-th-bytes"), n(bytes)],
  ];
  const tabs: [StatusFilter, string, number][] = [
    ["all", t("feather-profile-tab-all"), totalSubmissions],
    ["accepted", t("feather-contest-filter-accepted"), accepted],
    ["pending", t("feather-contest-filter-pending"), pending],
    ["rejected", t("feather-contest-filter-rejected"), rejected],
  ];
  const subCols = 6 + (showWords ? 1 : 0) + (showBytes ? 1 : 0);

  const openDiscussion = (s: ContestUserSubmission) =>
    setDiscussionArticle({
      id: s.id,
      title: s.title,
      status: s.status,
      user_name: username,
      submitter_username: username,
      word_count: s.word_count,
      byte_count: s.byte_count,
      re_review_requested: !!s.re_review_requested,
      re_review_note: s.re_review_note,
    });

  return (
    <div className="mx-auto max-w-7xl px-4 py-6 sm:px-6 sm:py-8 lg:px-8">
      <nav className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-muted-foreground">
        <Link href={`/contests/${code}`} className="inline-flex min-w-0 items-center gap-1.5 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5 shrink-0 rtl:rotate-180" aria-hidden="true" />
          <span className="break-words"><bdi>{profile.contest_name}</bdi></span>
        </Link>
      </nav>

      <div className="mt-5 grid items-start gap-6 lg:grid-cols-[18rem_1fr] lg:gap-8">
        {/* Who: identity card and this contest's numbers */}
        <aside className="overflow-hidden rounded-xl bg-card ring-1 ring-border/70 shadow-sm lg:sticky lg:top-20">
          <div className="flex flex-col items-center px-5 pb-5 pt-7 text-center">
            <span
              className="flex size-20 items-center justify-center rounded-full bg-accent text-3xl font-semibold text-accent-foreground ring-4 ring-background shadow-sm"
              aria-hidden="true"
            >
              {profile.username.charAt(0).toUpperCase()}
            </span>
            <h1 className="mt-4 text-xl font-semibold tracking-tight break-all"><bdi>{profile.username}</bdi></h1>
            <div className="mt-2">
              <UserBadge
                username={profile.username}
                role={profile.role}
                isContestOrganizer={Boolean(profile.is_contest_organizer)}
                isContestJury={Boolean(profile.is_contest_jury)}
              />
            </div>
            <div className="mt-3 flex flex-col items-center gap-1.5 text-sm">
              <a
                href={`${wiki}/wiki/Special:Contributions/${encodeURIComponent(profile.username)}`}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground hover:underline"
              >
                <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
                {t("feather-profile-contributions")}
              </a>
              <Link
                href={`/users/${encodeURIComponent(profile.username)}`}
                className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground hover:underline"
              >
                <User className="h-3.5 w-3.5" aria-hidden="true" />
                {t("feather-profile-all-contests")}
              </Link>
            </div>
          </div>
          <dl className="divide-y divide-border/60 border-t border-border/70">
            {stats.map(([Icon, label, value]) => (
              <div key={label} className="flex items-center gap-3 px-5 py-2.5 text-sm">
                <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                <dt className="flex-1 text-muted-foreground">{label}</dt>
                <dd className="font-semibold tabular-nums text-foreground">{value}</dd>
              </div>
            ))}
          </dl>
        </aside>

        <div className="min-w-0 space-y-10">
      <section aria-labelledby="subs-h">
        <SectionHeading id="subs-h" icon={FileText} title={t("feather-profile-submissions-heading")} />
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap gap-2" role="tablist" aria-label={t("feather-contest-filter-status")}>
            {tabs.map(([key, label, c]) => (
              <button
                key={key}
                type="button"
                role="tab"
                aria-selected={status === key}
                onClick={() => setStatus(key)}
                className={cn(
                  "inline-flex h-8 items-center gap-2 whitespace-nowrap rounded-full px-3.5 text-sm font-medium ring-1 transition-colors",
                  status === key
                    ? "bg-primary text-primary-foreground ring-primary shadow-xs inset-shadow-highlight"
                    : "bg-card text-foreground ring-border hover:bg-accent"
                )}
              >
                {label}
                <span
                  className={cn(
                    "rounded-full px-1.5 text-[11px] tabular-nums",
                    status === key ? "bg-primary-foreground/15" : "bg-muted text-muted-foreground"
                  )}
                >
                  {n(c)}
                </span>
              </button>
            ))}
          </div>
          {firstBatch.length > 5 && (
            <div className="relative w-full sm:w-60">
              <Search className="pointer-events-none absolute start-2.5 top-2.5 h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
              <Input
                value={submissionSearch}
                onChange={(e) => setSubmissionSearch(e.target.value)}
                placeholder={t("feather-profile-filter-articles")}
                aria-label={t("feather-profile-filter-articles")}
                className="h-8 ps-8 text-sm"
              />
            </div>
          )}
        </div>

        {submissions.length === 0 && !loadingMore ? (
          <p className="mt-4 rounded-xl bg-card px-4 py-12 text-center text-sm text-muted-foreground ring-1 ring-border/70 shadow-sm">
            {firstBatch.length === 0 ? t("feather-profile-no-participated") : t("feather-profile-no-submissions-match")}
          </p>
        ) : (
          <div className="relative mt-4 overflow-x-auto rounded-xl bg-card ring-1 ring-border/70 shadow-sm">
            <table className="w-full min-w-[820px] text-sm">
              <thead className="bg-muted/40">
                <tr className="border-b border-border/70">
                  <th className={`${th} text-start`}>{t("feather-profile-th-article")}</th>
                  <th className={`${th} text-start`}>{t("feather-profile-th-status")}</th>
                  <th className={`${th} text-start`}>{t("feather-profile-th-jury")}</th>
                  <th className={`${th} text-start`}>{t("feather-profile-th-comment")}</th>
                  {showWords && <th className={`${th} text-end`}>{t("feather-profile-th-words")}</th>}
                  {showBytes && <th className={`${th} text-end`}>{t("feather-profile-th-bytes")}</th>}
                  <th className={`${th} text-start`}>{t("feather-profile-th-submitted")}</th>
                  <th className={`${th} text-start`}>
                    <span className="sr-only">{t("feather-profile-th-actions")}</span>
                  </th>
                </tr>
              </thead>
              <WindowRows
                count={submissions.length}
                colSpan={subCols}
                estimate={64}
                rowKey={(i) => submissions[i]?.id ?? i}
                onNearEnd={loadMore}
              >
                {(i) => {
                  const s = submissions[i];
                  return (
                    <>
                      <td className={`${td} min-w-[12rem]`}>
                        <a
                          href={`${wiki}/wiki/${encodeURIComponent(s.title)}`}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="font-medium break-words hover:underline"
                        >
                          <bdi>{s.title}</bdi>
                        </a>
                      </td>
                      <td className={td}>
                        <StatusText status={s.status} />
                      </td>
                      <td className={td}>
                        <ReviewJury reviews={s.reviews} />
                      </td>
                      <td className={td}>
                        <ReviewComment reviews={s.reviews} />
                      </td>
                      {showWords && <td className={`${td} text-end tabular-nums`}>{n(s.word_count)}</td>}
                      {showBytes && <td className={`${td} text-end tabular-nums`}>{n(s.byte_count)}</td>}
                      <td className={`${td} whitespace-nowrap text-muted-foreground`}>{date(s.submitted_at)}</td>
                      <td className="py-2 pe-3 text-end whitespace-nowrap">
                        {s.status === "rejected" && s.re_review_requested ? (
                          <Button variant="ghost" size="sm" onClick={() => openDiscussion(s)} className="h-7 gap-1.5 text-xs text-warning">
                            <RefreshCw className="h-3 w-3" aria-hidden="true" />
                            {t("feather-rereview-badge")}
                          </Button>
                        ) : s.status === "rejected" && isViewingSelf ? (
                          <Button variant="outline" size="sm" onClick={() => openDiscussion(s)} className="h-7 gap-1.5 text-xs">
                            <RefreshCw className="h-3 w-3" aria-hidden="true" />
                            {t("feather-rereview-btn")}
                          </Button>
                        ) : (
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => openDiscussion(s)}
                            className="h-7 gap-1.5 text-xs text-muted-foreground hover:text-foreground"
                          >
                            <MessageSquare className="h-3.5 w-3.5" aria-hidden="true" />
                            {t("feather-discussion-btn-empty")}
                          </Button>
                        )}
                      </td>
                    </>
                  );
                }}
              </WindowRows>
            </table>
          </div>
        )}
        <p className="mt-3 text-xs text-muted-foreground" aria-live="polite">
          {t("feather-contest-showing-subset", n(submissions.length), n(status === "all" ? totalSubmissions : tabs.find(([k]) => k === status)![2]))}
        </p>
      </section>

      {profile.reviews && profile.reviews.length > 0 && (
        <section aria-labelledby="revs-h">
          <SectionHeading id="revs-h" icon={Gavel} title={t("feather-profile-reviews-heading")} />
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
            <span className="text-sm text-muted-foreground">{t("feather-profile-count-reviews", n(profile.reviews.length))}</span>
            {profile.reviews.length > 5 && (
              <div className="relative w-full sm:w-60">
                <Search className="pointer-events-none absolute start-2.5 top-2.5 h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
                <Input
                  value={reviewSearch}
                  onChange={(e) => setReviewSearch(e.target.value)}
                  placeholder={t("feather-profile-filter-reviews")}
                  aria-label={t("feather-profile-filter-reviews")}
                  className="h-8 ps-8 text-sm"
                />
              </div>
            )}
          </div>
          {reviews.length === 0 ? (
            <p className="mt-4 rounded-xl bg-card px-4 py-12 text-center text-sm text-muted-foreground ring-1 ring-border/70 shadow-sm">
              {t("feather-profile-no-reviews-match")}
            </p>
          ) : (
            <div className="relative mt-4 overflow-x-auto rounded-xl bg-card ring-1 ring-border/70 shadow-sm">
              <table className="w-full min-w-[640px] text-sm">
                <thead className="bg-muted/40">
                  <tr className="border-b border-border/70">
                    <th className={`${th} text-start`}>{t("feather-profile-th-article")}</th>
                    <th className={`${th} text-start`}>{t("feather-profile-th-submitter")}</th>
                    <th className={`${th} text-start`}>{t("feather-profile-th-decision")}</th>
                    <th className={`${th} text-start`}>{t("feather-profile-th-reviewed")}</th>
                  </tr>
                </thead>
                <WindowRows count={reviews.length} colSpan={4} estimate={56} rowKey={(i) => i}>
                  {(i) => {
                    const r = reviews[i];
                    return (
                      <>
                        <td className={`${td} min-w-[12rem]`}>
                          <a
                            href={`${wiki}/wiki/${encodeURIComponent(r.article_title)}`}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="font-medium break-words hover:underline"
                          >
                            <bdi>{r.article_title}</bdi>
                          </a>
                          {r.comment && (
                            <p className="mt-1 text-xs break-words whitespace-pre-line text-muted-foreground">{r.comment}</p>
                          )}
                        </td>
                        <td className={`${td} break-words`}>
                          <Link href={`/contests/${code}/users/${encodeURIComponent(r.submitter)}`} className="hover:underline">
                            <bdi>{r.submitter}</bdi>
                          </Link>
                        </td>
                        <td className={td}>
                          <StatusText status={r.decision} />
                        </td>
                        <td className={`${td} whitespace-nowrap text-muted-foreground`}>{date(r.reviewed_at)}</td>
                      </>
                    );
                  }}
                </WindowRows>
              </table>
            </div>
          )}
        </section>
      )}
        </div>
      </div>

      <ArticleDiscussionModal
        isOpen={!!discussionArticle}
        onClose={() => setDiscussionArticle(null)}
        article={discussionArticle}
        contestCode={code}
        currentUsername={me?.wiki_username}
        isJuryOrOrganizer={isJuryOrOrganizer}
        onReReviewRequested={() => {
          refetch();
        }}
      />
    </div>
  );
}
