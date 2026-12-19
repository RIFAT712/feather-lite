import { Metadata } from "next";
import {
  getServerContest,
  getServerMe,
  getServerStandings,
  getServerContestArticles,
  getServerJuryStats,
} from "@/lib/server-api";
import { getServerLocale, getServerMessages } from "@/i18n/server";
import en from "@/i18n/en.json";
import ContestDashboardClient from "./ContestDashboardClient";

interface PageProps {
  params: Promise<{ code: string }>;
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { code } = await params;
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
  const ogImageUrl = `${siteUrl}${contestPath}/opengraph-image`;

  return {
    title,
    description,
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
          alt: title,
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

export default async function ContestDashboardPage({ params }: PageProps) {
  const { code } = await params;
  const contestPromise = getServerContest(code);
  const [contest, me, standings, articles, juryStats] = await Promise.all([
    contestPromise,
    getServerMe(),
    getServerStandings(code),
    getServerContestArticles(code, 50),
    // Campaigns have no central jury statistics (the API answers 400).
    contestPromise.then((c) => (c?.is_umbrella ? null : getServerJuryStats(code))),
  ]);

  return (
    <ContestDashboardClient
      code={code}
      initialContest={contest}
      initialMe={me}
      initialStandings={standings}
      initialArticles={articles}
      initialJuryStats={juryStats}
      serverNow={Date.now()}
    />
  );
}
