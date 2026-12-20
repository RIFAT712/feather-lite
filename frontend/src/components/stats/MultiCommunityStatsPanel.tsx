"use client";

import React, { useMemo } from "react";
import Link from "next/link";
import { Contest } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import { getProjectMeta, getWikiInfo } from "@/lib/wikis";
import { Card } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

/* A campaign's statistics open with one table of its community editions. The
   header already carries the campaign totals, the Global leaderboard the people,
   so the old KPI cards, survival strip, bar chart and three overlapping tables
   are gone (board direction for the contest tabs, 20 Dec 2026). */
export default function MultiCommunityStatsPanel({ contest }: { contest: Contest }) {
  const { t, n, locale } = useI18n();

  const communities = useMemo(
    () => [...(contest.sub_contests || [])].sort((a, b) => (b.total_articles || 0) - (a.total_articles || 0)),
    [contest.sub_contests]
  );
  const maxSubmitted = Math.max(1, ...communities.map((c) => c.total_articles || 0));

  if (!communities.length) return null;

  return (
    <section aria-labelledby="stats-communities-h" className="space-y-3">
      <h2 id="stats-communities-h" className="text-lg font-semibold tracking-tight">
        {t("feather-campaign-tab-communities")}
      </h2>
      <Card className="rounded-xl overflow-hidden p-0">
        <div className="overflow-x-auto">
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent bg-muted/40">
                <TableHead className="text-xs">{t("feather-campaign-tab-communities")}</TableHead>
                <TableHead className="text-xs text-right">{t("feather-stats-participants")}</TableHead>
                <TableHead className="text-xs text-right">{t("feather-stats-col-submitted")}</TableHead>
                <TableHead className="text-xs text-right">{t("feather-stats-col-accepted")}</TableHead>
                <TableHead className="text-xs text-right">{t("feather-contest-col-status")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {communities.map((sub) => {
                const info = getWikiInfo(sub.wiki_dbname);
                const meta = getProjectMeta(sub.wiki_dbname);
                const wiki = info?.nativeName || info?.englishName || (locale === "bn" ? meta.nativeName : meta.name);
                const submitted = sub.total_articles || 0;
                const ended = sub.status === "ended";
                return (
                  <TableRow key={sub.id}>
                    <TableCell className="min-w-[180px]">
                      <Link href={`/contests/${sub.code}`} className="text-sm font-medium hover:text-primary hover:underline">
                        {sub.name}
                      </Link>
                      <div className="text-xs text-muted-foreground">{wiki}</div>
                    </TableCell>
                    <TableCell className="text-sm text-right tabular-nums">{n(sub.total_submitters || 0)}</TableCell>
                    <TableCell className="text-sm text-right tabular-nums">
                      <div className="flex items-center justify-end gap-2">
                        <span className="hidden sm:block h-1.5 w-16 rounded-full bg-muted overflow-hidden" aria-hidden="true">
                          <span className="block h-full rounded-full bg-primary" style={{ width: `${(submitted / maxSubmitted) * 100}%` }} />
                        </span>
                        {n(submitted)}
                      </div>
                    </TableCell>
                    <TableCell className="text-sm text-right tabular-nums">{n(sub.accepted_articles || 0)}</TableCell>
                    <TableCell className="text-xs text-right whitespace-nowrap">
                      <span className="inline-flex items-center gap-1.5 text-muted-foreground">
                        <span className={`size-1.5 rounded-full ${ended ? "bg-muted-foreground/50" : "bg-success"}`} />
                        {ended ? t("feather-contest-status-ended") : t("feather-contest-status-active")}
                      </span>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      </Card>
    </section>
  );
}
