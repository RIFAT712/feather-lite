"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { fetchUserProfile, GlobalUserProfile } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import { ArrowLeft, ExternalLink } from "lucide-react";
import UserBadge from "@/components/users/UserBadge";

interface UserGlobalProfileClientProps {
  username: string;
  initialProfile?: GlobalUserProfile | null;
}

const th = "py-2 pe-4 text-xs font-medium text-muted-foreground whitespace-nowrap";
const td = "py-3 pe-4";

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

  const { data: profile, isLoading, error } = useQuery<GlobalUserProfile>({
    queryKey: ["userProfile", username],
    queryFn: () => fetchUserProfile(username),
    initialData: initialProfile || undefined,
    enabled: !!username,
  });

  if (isLoading) {
    return (
      <div className="mx-auto max-w-6xl space-y-6 px-4 py-10 sm:px-8" aria-busy="true">
        <div className="h-8 w-56 animate-pulse rounded bg-muted" />
        <div className="h-14 w-full max-w-lg animate-pulse rounded bg-muted" />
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
  const reviewsGiven = profile.judged_contests.reduce((s, c) => s + (c.reviews?.length || 0), 0);

  const judges = profile.judged_contests.length > 0;
  const juryOnly = judges && contests.length === 0;
  const stats: [string, string][] = juryOnly
    ? []
    : [
        [t("feather-profile-stat-entered"), n(contests.length)],
        [t("feather-profile-stat-submitted"), n(submitted)],
        [t("feather-profile-stat-accepted"), n(accepted)],
        [t("feather-profile-stat-rate"), decided ? `${n(Math.round((accepted / decided) * 100))}%` : "—"],
      ];
  if (juryOnly) stats.push([t("feather-profile-stat-judged"), n(profile.judged_contests.length)]);
  if (judges) stats.push([t("feather-profile-stat-reviews"), n(reviewsGiven)]);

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

  return (
    <div className="mx-auto max-w-6xl px-4 py-8 sm:px-8 sm:py-10">
      <Link href="/" className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
        {t("feather-profile-back-contests")}
      </Link>

      <header className="mt-6">
        <div className="flex flex-wrap items-center gap-2">
          <h1 className="text-2xl font-semibold tracking-tight break-words sm:text-3xl">{profile.username}</h1>
          <UserBadge username={profile.username} role={profile.role} />
        </div>
        <a
          href={`https://meta.wikimedia.org/wiki/Special:CentralAuth/${encodeURIComponent(profile.username)}`}
          target="_blank"
          rel="noopener noreferrer"
          className="mt-1 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground hover:underline"
        >
          {t("feather-profile-view-wiki")}
          <ExternalLink className="h-3 w-3" aria-hidden="true" />
        </a>

        <dl
          className={`mt-6 grid grid-cols-2 gap-y-4 border-y border-border py-4 sm:divide-x sm:divide-border ${
            stats.length === 5 ? "sm:grid-cols-5" : "sm:grid-cols-4"
          }`}
        >
          {stats.map(([label, value]) => (
            <div key={label} className="sm:px-5 sm:first:ps-0">
              <dd className="text-xl font-semibold tabular-nums">{value}</dd>
              <dt className="text-sm text-muted-foreground">{label}</dt>
            </div>
          ))}
        </dl>
      </header>

      {months.length > 0 && (
        <section className="mt-10" aria-labelledby="act-h">
          <h2 id="act-h" className="text-lg font-semibold">
            {t("feather-profile-sec-activity")}
          </h2>
          <ol className="mt-4 flex h-16 items-end gap-[3px]" role="list">
            {months.map((m) => {
              const c = byMonth.get(m) || 0;
              const label = t("feather-profile-activity-bar", monthName(m), n(c));
              return (
                <li key={m} className="flex h-full flex-1 items-end" title={label}>
                  <span className="sr-only">{label}</span>
                  <div
                    className={`w-full rounded-t-[4px] ${c ? "bg-[var(--chart-accepted)]" : "bg-muted"}`}
                    style={{ height: c ? `${Math.max(6, (c / peak) * 100)}%` : 2 }}
                  />
                </li>
              );
            })}
          </ol>
          <div className="mt-1.5 flex justify-between text-xs text-muted-foreground" aria-hidden="true">
            <span>{monthName(months[0])}</span>
            <span>{monthName(months[months.length - 1])}</span>
          </div>
        </section>
      )}

      {!juryOnly && (
      <section className="mt-10" aria-labelledby="contests-h">
        <h2 id="contests-h" className="border-b border-border pb-3 text-lg font-semibold">
          {t("feather-profile-sec-contests")}
        </h2>
        {contests.length === 0 ? (
          <p className="py-10 text-center text-sm text-muted-foreground">{t("feather-profile-no-participated")}</p>
        ) : (
          <div className="relative overflow-x-auto">
            <table className="w-full min-w-[560px] text-sm">
              <thead>
                <tr className="border-b border-border">
                  <th className={`${th} text-start`}>{t("feather-profile-th-contest")}</th>
                  <th className={`${th} text-start`}>{t("feather-profile-th-breakdown")}</th>
                  <th className={`${th} text-end`}>{t("feather-profile-stat-submitted")}</th>
                  <th className={`${th} text-end`}>{t("feather-profile-stat-accepted")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {contests.map((c) => (
                  <tr key={c.code}>
                    <td className={`${td} min-w-[14rem]`}>
                      <Link
                        href={`/contests/${c.code}/users/${encodeURIComponent(profile.username)}`}
                        className="font-medium break-words hover:underline"
                      >
                        {c.name}
                      </Link>
                      <div className="mt-0.5 text-xs text-muted-foreground">{c.wiki_dbname || c.code}</div>
                    </td>
                    <td className={td}>
                      <ResultBar a={c.accepted} p={c.pending} r={c.rejected} />
                      <div className="mt-1 text-xs whitespace-nowrap text-muted-foreground">
                        {t("feather-profile-count-pending", n(c.pending))} · {t("feather-profile-count-rejected", n(c.rejected))}
                      </div>
                    </td>
                    <td className={`${td} text-end tabular-nums`}>{n(c.valid.length)}</td>
                    <td className={`${td} text-end font-medium tabular-nums`}>{n(c.accepted)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      )}

      {judges && (
        <section className="mt-12" aria-labelledby="jury-h">
          <h2 id="jury-h" className="border-b border-border pb-3 text-lg font-semibold">
            {t("feather-profile-sec-jury")}
          </h2>
          <div className="relative overflow-x-auto">
            <table className="w-full min-w-[560px] text-sm">
              <thead>
                <tr className="border-b border-border">
                  <th className={`${th} text-start`}>{t("feather-profile-th-contest")}</th>
                  <th className={`${th} text-start`}>{t("feather-profile-th-role")}</th>
                  <th className={`${th} text-end`}>{t("feather-profile-th-reviews")}</th>
                  <th className={`${th} text-end`}>{t("feather-contest-filter-accepted")}</th>
                  <th className={`${th} text-end`}>{t("feather-contest-filter-rejected")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {profile.judged_contests.map((c) => (
                  <tr key={c.code}>
                    <td className={`${td} min-w-[14rem]`}>
                      <Link
                        href={`/contests/${c.code}/users/${encodeURIComponent(profile.username)}`}
                        className="font-medium break-words hover:underline"
                      >
                        {c.name}
                      </Link>
                    </td>
                    <td className={`${td} whitespace-nowrap text-muted-foreground`}>{roleName(c.role_in_contest)}</td>
                    <td className={`${td} text-end tabular-nums`}>{n(c.reviews?.length || 0)}</td>
                    <td className={`${td} text-end tabular-nums`}>{n(c.stats?.accepted || 0)}</td>
                    <td className={`${td} text-end tabular-nums`}>{n(c.stats?.rejected || 0)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </div>
  );
}
