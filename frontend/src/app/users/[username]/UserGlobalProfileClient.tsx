"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import type { LucideIcon } from "lucide-react";
import {
  ArrowLeft,
  BarChart3,
  CheckCircle2,
  ExternalLink,
  FileText,
  Gavel,
  Percent,
  Trophy,
  Type,
} from "lucide-react";
import { fetchUserProfile, GlobalUserProfile } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import UserBadge from "@/components/users/UserBadge";
import { SectionHeading, StatusBadge, DateRange, contestPhase } from "@/components/feather/ui";
import { cn } from "cn";

interface UserGlobalProfileClientProps {
  username: string;
  initialProfile?: GlobalUserProfile | null;
}

const th = "px-4 py-2.5 text-xs font-medium text-muted-foreground whitespace-nowrap";
const td = "px-4 py-3";

/** Accepted / pending / rejected as one thin bar with 2px gaps. */
function ResultBar({ a, p, r }: { a: number; p: number; r: number }) {
  const total = a + p + r;
  if (!total) return <span className="text-muted-foreground">—</span>;
  return (
    <div className="flex h-1.5 w-28 gap-[2px] overflow-hidden rounded-full bg-muted" aria-hidden="true">
      {a > 0 && <div className="bg-[var(--chart-accepted)]" style={{ width: `${(a / total) * 100}%` }} />}
      {p > 0 && <div className="bg-[var(--chart-pending)]" style={{ width: `${(p / total) * 100}%` }} />}
      {r > 0 && <div className="bg-[var(--chart-rejected)]" style={{ width: `${(r / total) * 100}%` }} />}
    </div>
  );
}

export default function UserGlobalProfileClient({ username, initialProfile }: UserGlobalProfileClientProps) {
  const { t, n, formatDate } = useI18n();
  const [tab, setTab] = useState<"entered" | "jury" | null>(null);

  const { data: profile, isLoading, error } = useQuery<GlobalUserProfile>({
    queryKey: ["userProfile", username],
    queryFn: () => fetchUserProfile(username),
    initialData: initialProfile || undefined,
    enabled: !!username,
  });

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
        <p className="mt-2 text-sm text-muted-foreground">{t("feather-profile-not-found-desc", username)}</p>
        <Link href="/" className="mt-6 inline-block text-sm hover:underline">
          {t("feather-profile-back-contests")}
        </Link>
      </div>
    );
  }

  const contests = profile.participated_contests.map((c) => {
    const valid = c.articles.filter((a) => a.status !== "validation_failed");
    const k = (s: string) => valid.filter((a) => a.status === s).length;
    return { ...c, valid, accepted: k("accepted"), pending: k("pending"), rejected: k("rejected") };
  });
  const submitted = contests.reduce((s, c) => s + c.valid.length, 0);
  const accepted = contests.reduce((s, c) => s + c.accepted, 0);
  const decided = accepted + contests.reduce((s, c) => s + c.rejected, 0);
  const wordsAccepted = contests.reduce(
    (s, c) => s + c.valid.reduce((w, a) => w + (a.status === "accepted" ? a.word_count || 0 : 0), 0),
    0
  );
  const reviewsGiven = profile.judged_contests.reduce((s, c) => s + (c.reviews?.length || 0), 0);
  const judges = profile.judged_contests.length > 0;

  const stats: [LucideIcon, string, string][] = [
    ...(contests.length
      ? ([
          [Trophy, t("feather-profile-stat-entered"), n(contests.length)],
          [FileText, t("feather-profile-stat-submitted"), n(submitted)],
          [CheckCircle2, t("feather-profile-stat-accepted"), n(accepted)],
          [Type, t("feather-profile-stat-words-accepted"), n(wordsAccepted)],
          [Percent, t("feather-profile-stat-rate"), decided ? `${n(Math.round((accepted / decided) * 100))}%` : "—"],
        ] as [LucideIcon, string, string][])
      : []),
    ...(judges
      ? ([
          [Gavel, t("feather-profile-stat-judged"), n(profile.judged_contests.length)],
          [BarChart3, t("feather-profile-stat-reviews"), n(reviewsGiven)],
        ] as [LucideIcon, string, string][])
      : []),
  ];

  // Submissions per month over the last 12 months.
  const byMonth = new Map<string, number>();
  for (const c of contests) for (const a of c.valid) if (a.submitted_at) {
    const m = a.submitted_at.slice(0, 7);
    byMonth.set(m, (byMonth.get(m) || 0) + 1);
  }
  const months: string[] = [];
  if (byMonth.size) {
    const d = new Date();
    d.setUTCDate(1);
    for (let i = 0; i < 12; i++) {
      months.unshift(`${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`);
      d.setUTCMonth(d.getUTCMonth() - 1);
    }
  }
  const peak = Math.max(1, ...months.map((m) => byMonth.get(m) || 0));
  const monthName = (m: string) => formatDate(`${m}-01T00:00:00Z`, { timeZone: "UTC", month: "short", year: "numeric" });

  const roleName = (r: string) =>
    r === "owner" ? t("feather-profile-role-creator") : r === "organizer" ? t("feather-role-organizer") : r === "jury" ? t("feather-role-jury") : r;

  const tabs = [
    ...(contests.length ? [{ id: "entered" as const, label: t("feather-profile-sec-contests"), count: contests.length }] : []),
    ...(judges ? [{ id: "jury" as const, label: t("feather-profile-sec-jury"), count: profile.judged_contests.length }] : []),
  ];
  const current = tab ?? tabs[0]?.id ?? "entered";
  const userLink = (code: string) => `/contests/${code}/users/${encodeURIComponent(profile.username)}`;

  return (
    <div className="mx-auto max-w-7xl px-4 py-6 sm:px-6 sm:py-8 lg:px-8">
      <Link href="/" className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
        {t("feather-profile-back-contests")}
      </Link>

      <div className="mt-5 grid items-start gap-6 lg:grid-cols-[18rem_1fr] lg:gap-8">
        {/* Who: identity card and the person's numbers */}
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
              <UserBadge username={profile.username} role={profile.role} />
            </div>
            <a
              href={`https://meta.wikimedia.org/wiki/Special:CentralAuth/${encodeURIComponent(profile.username)}`}
              target="_blank"
              rel="noopener noreferrer"
              className="mt-3 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground hover:underline"
            >
              <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
              {t("feather-profile-view-wiki")}
            </a>
          </div>
          {stats.length > 0 && (
            <dl className="divide-y divide-border/60 border-t border-border/70">
              {stats.map(([Icon, label, value]) => (
                <div key={label} className="flex items-center gap-3 px-5 py-2.5 text-sm">
                  <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <dt className="flex-1 text-muted-foreground">{label}</dt>
                  <dd className="font-semibold tabular-nums text-foreground">{value}</dd>
                </div>
              ))}
            </dl>
          )}
        </aside>

        <div className="min-w-0 space-y-10">
          {months.length > 0 && (
            <section aria-labelledby="act-h">
              <SectionHeading id="act-h" icon={BarChart3} title={t("feather-profile-contributions")} />
              <div className="mt-4 rounded-xl bg-card p-5 ring-1 ring-border/70 shadow-sm">
                <h3 className="text-sm font-medium text-foreground">{t("feather-profile-sec-activity")}</h3>
                <ol className="mt-4 flex h-28 items-end gap-1" role="list">
                  {months.map((m) => {
                    const c = byMonth.get(m) || 0;
                    const label = t("feather-profile-activity-bar", monthName(m), n(c));
                    return (
                      <li key={m} className="group relative flex h-full flex-1 items-end" title={label}>
                        <span className="sr-only">{label}</span>
                        <div
                          className={cn("w-full rounded-t-[4px] transition-opacity", c ? "bg-[var(--chart-accepted)] group-hover:opacity-80" : "bg-muted")}
                          style={{ height: c ? `${Math.max(6, (c / peak) * 100)}%` : 2 }}
                        />
                      </li>
                    );
                  })}
                </ol>
                <div className="mt-2 flex justify-between text-xs text-muted-foreground" aria-hidden="true">
                  <span>{monthName(months[0])}</span>
                  <span>{monthName(months[months.length - 1])}</span>
                </div>
              </div>
            </section>
          )}

          <section aria-labelledby="contests-h">
            <SectionHeading id="contests-h" icon={Trophy} title={t("feather-profile-all-contests")} />

            {tabs.length > 1 && (
              <div className="mt-4 flex flex-wrap gap-2" role="tablist">
                {tabs.map((x) => (
                  <button
                    key={x.id}
                    type="button"
                    role="tab"
                    aria-selected={current === x.id}
                    onClick={() => setTab(x.id)}
                    className={cn(
                      "inline-flex h-8 items-center gap-2 rounded-full px-3.5 text-sm font-medium ring-1 transition-colors",
                      current === x.id
                        ? "bg-primary text-primary-foreground ring-primary shadow-xs inset-shadow-highlight"
                        : "bg-card text-foreground ring-border hover:bg-accent"
                    )}
                  >
                    {x.label}
                    <span
                      className={cn(
                        "rounded-full px-1.5 text-[11px] tabular-nums",
                        current === x.id ? "bg-primary-foreground/15" : "bg-muted text-muted-foreground"
                      )}
                    >
                      {n(x.count)}
                    </span>
                  </button>
                ))}
              </div>
            )}

            <div className="mt-4 overflow-hidden rounded-xl bg-card ring-1 ring-border/70 shadow-sm">
              {tabs.length === 0 ? (
                <p className="px-4 py-12 text-center text-sm text-muted-foreground">{t("feather-profile-no-participated")}</p>
              ) : current === "entered" ? (
                <div className="overflow-x-auto">
                  <table className="w-full min-w-[640px] text-sm">
                    <thead className="bg-muted/40">
                      <tr className="border-b border-border/70">
                        <th className={`${th} text-start`}>{t("feather-profile-th-contest")}</th>
                        <th className={`${th} text-start`}>{t("feather-profile-th-status")}</th>
                        <th className={`${th} text-start`}>{t("feather-profile-th-breakdown")}</th>
                        <th className={`${th} text-end`}>{t("feather-profile-stat-submitted")}</th>
                        <th className={`${th} text-end`}>{t("feather-profile-stat-accepted")}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border/60">
                      {contests.map((c) => (
                        <tr key={c.code} className="hover:bg-muted/30">
                          <td className={`${td} min-w-[14rem]`}>
                            <Link href={userLink(c.code)} className="font-medium break-words hover:underline">
                              <bdi>{c.name}</bdi>
                            </Link>
                            <div className="mt-0.5 text-xs text-muted-foreground">
                              {c.start_date && c.end_date ? <DateRange start={c.start_date} end={c.end_date} /> : c.wiki_dbname || c.code}
                            </div>
                          </td>
                          <td className={td}>
                            {c.start_date && c.end_date && <StatusBadge phase={contestPhase({ start_date: c.start_date, end_date: c.end_date })} />}
                          </td>
                          <td className={td}>
                            <ResultBar a={c.accepted} p={c.pending} r={c.rejected} />
                            <div className="mt-1 text-xs whitespace-nowrap text-muted-foreground">
                              {t("feather-profile-count-pending", n(c.pending))} · {t("feather-profile-count-rejected", n(c.rejected))}
                            </div>
                          </td>
                          <td className={`${td} text-end tabular-nums`}>{n(c.valid.length)}</td>
                          <td className={`${td} text-end font-semibold tabular-nums`}>{n(c.accepted)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full min-w-[640px] text-sm">
                    <thead className="bg-muted/40">
                      <tr className="border-b border-border/70">
                        <th className={`${th} text-start`}>{t("feather-profile-th-contest")}</th>
                        <th className={`${th} text-start`}>{t("feather-profile-th-role")}</th>
                        <th className={`${th} text-end`}>{t("feather-profile-th-reviews")}</th>
                        <th className={`${th} text-end`}>{t("feather-contest-filter-accepted")}</th>
                        <th className={`${th} text-end`}>{t("feather-contest-filter-rejected")}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border/60">
                      {profile.judged_contests.map((c) => (
                        <tr key={c.code} className="hover:bg-muted/30">
                          <td className={`${td} min-w-[14rem]`}>
                            <Link href={userLink(c.code)} className="font-medium break-words hover:underline">
                              <bdi>{c.name}</bdi>
                            </Link>
                            {c.start_date && c.end_date && (
                              <div className="mt-0.5 text-xs text-muted-foreground">
                                <DateRange start={c.start_date} end={c.end_date} />
                              </div>
                            )}
                          </td>
                          <td className={`${td} whitespace-nowrap text-muted-foreground`}>{roleName(c.role_in_contest)}</td>
                          <td className={`${td} text-end font-semibold tabular-nums`}>{n(c.reviews?.length || 0)}</td>
                          <td className={`${td} text-end tabular-nums`}>{n(c.stats?.accepted || 0)}</td>
                          <td className={`${td} text-end tabular-nums`}>{n(c.stats?.rejected || 0)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </section>
        </div>
      </div>
    </div>
  );
}
