import { Metadata } from "next";
import type { Contest } from "@/lib/api";
import {
  getServerContest,
  getServerMe,
  getServerStandings,
  getServerContestArticles,
  getServerJuryStats,
  getServerContestStats,
} from "@/lib/server-api";
import { getServerLocale, getServerMessages } from "@/i18n/server";
import en from "@/i18n/en.json";
import ContestDashboardClient from "./ContestDashboardClient";

// Hosts the settings and statistics tabs: never serve a cached snapshot (AGENTS.md 5.H).
export const dynamic = "force-dynamic";
export const revalidate = 0;

interface PageProps {
  params: Promise<{ code: string }>;
  searchParams: Promise<{ tab?: string }>;
}

export async function generateMetadata({ params, searchParams }: PageProps): Promise<Metadata> {
  const { code } = await params;
  const { tab } = await searchParams;
  const [contest, messages] = await Promise.all([
    getServerContest(code),
    getServerLocale().then(getServerMessages),
  ]);

  const title = contest?.name || "Contest";
  // The visitor's language when the contest has no description of its own.
  const fallback = messages?.["feather-contest-meta-fallback"] || (en as Record<string, unknown>)["feather-contest-meta-fallback"] as string;
  const description = contest?.description?.trim() || fallback.replace("$1", contest?.name || code);
  const contestPath = `/contests/${encodeURIComponent(code)}`;
  const siteUrl = process.env.NEXT_PUBLIC_APP_URL || "https://feather.toolforge.org";
  const contestUrl = `${siteUrl}${contestPath}`;
  // The site-wide card: a per-contest image with live counts went stale in chat and social caches (removed 21 Dec 2026).
  const ogImageUrl = `${siteUrl}/opengraph-image`;

  return {
    title,
    description,
    // Settings, the jury hub and chat are for participants, not search results (they were noindex as pages).
    ...(tab === "settings" || tab === "jury" || tab === "chat" ? { robots: { index: false, follow: true } } : {}),
    alternates: {
      canonical: contestPath,
    },
    openGraph: {
      title,
      description,
      url: contestUrl,
      type: "website",
      siteName: "Feather",
      images: [
        {
          url: ogImageUrl,
          width: 1200,
          height: 630,
          alt: "Feather",
          type: "image/png",
        },
      ],
    },
    twitter: {
      card: "summary_large_image",
      title,
      description,
      images: [ogImageUrl],
    },
  };
}

// schema.org Event, so search engines can list the contest with its dates.
function contestJsonLd(c: Contest) {
  const siteUrl = process.env.NEXT_PUBLIC_APP_URL || "https://feather.toolforge.org";
  return {
    "@context": "https://schema.org",
    "@type": "Event",
    name: c.name,
    url: `${siteUrl}/contests/${encodeURIComponent(c.code)}`,
    startDate: c.start_date,
    endDate: c.end_date,
    eventStatus: "https://schema.org/EventScheduled",
    eventAttendanceMode: "https://schema.org/OnlineEventAttendanceMode",
    location: { "@type": "VirtualLocation", url: c.wiki_url || `${siteUrl}/contests/${encodeURIComponent(c.code)}` },
    organizer: { "@type": "Organization", name: "Feather", url: siteUrl },
    ...(c.description?.trim() ? { description: c.description.trim().slice(0, 500) } : {}),
  };
}

export default async function ContestDashboardPage({ params, searchParams }: PageProps) {
  const { code } = await params;
  const { tab } = await searchParams;
  const contestPromise = getServerContest(code);
  const [contest, me, standings, articles, juryStats, contestStats] = await Promise.all([
    contestPromise,
    getServerMe(),
    getServerStandings(code),
    getServerContestArticles(code, 50),
    // Campaigns have no central jury statistics (the API answers 400).
    contestPromise.then((c) => (c?.is_umbrella ? null : getServerJuryStats(code))),
    // Statistics are heavy: fetched on the server only when that tab is opened directly.
    tab === "stats" ? getServerContestStats(code) : null,
  ]);

  return (
    <>
      {/* Only public contests: not ones awaiting approval, rejected or deleted. */}
      {contest && (contest.status === "active" || contest.status === "ended") && (
        <script
          type="application/ld+json"
          // "<" escaped: the name and description are user text and must not close the script element.
          dangerouslySetInnerHTML={{ __html: JSON.stringify(contestJsonLd(contest)).replace(/</g, "\\u003c") }}
        />
      )}
      <ContestDashboardClient
      code={code}
      initialContest={contest}
      initialMe={me}
      initialStandings={standings}
      initialArticles={articles}
      initialJuryStats={juryStats}
      initialContestStats={contestStats}
      serverNow={Date.now()}
    />
    </>
  );
}
