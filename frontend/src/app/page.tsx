import { Metadata } from "next";
import type { Contest } from "@/lib/api";
import { getServerContests, getServerPlatformOverview, getServerMe, getServerUserProfile } from "@/lib/server-api";
import { getServerLocale, getServerMessages } from "@/i18n/server";
import en from "@/i18n/en.json";
import HomeClient from "./HomeClient";

export const dynamic = "force-dynamic";
export const revalidate = 0;

const siteUrl = process.env.NEXT_PUBLIC_APP_URL || "https://feather.toolforge.org";

export async function generateMetadata(): Promise<Metadata> {
  const key = "feather-home-meta-description";
  const messages = await getServerMessages(await getServerLocale());
  return {
    title: { absolute: "Feather — Wikimedia article contests" },
    alternates: { canonical: "/" },
    description: messages?.[key] || (en as Record<string, unknown>)[key] as string,
  };
}

// Running and upcoming contests as events, for search engines.
function contestsJsonLd(contests: Contest[]) {
  const now = Date.now();
  const live = contests.filter((c) => new Date(c.end_date).getTime() > now).slice(0, 20);
  return live.length > 0 && {
    "@context": "https://schema.org",
    "@type": "ItemList",
    itemListElement: live.map((c, i) => ({
      "@type": "ListItem",
      position: i + 1,
      item: {
        "@type": "Event",
        name: c.name,
        url: `${siteUrl}/contests/${encodeURIComponent(c.code)}`,
        startDate: c.start_date,
        endDate: c.end_date,
        eventAttendanceMode: "https://schema.org/OnlineEventAttendanceMode",
        location: { "@type": "VirtualLocation", url: c.wiki_url },
        ...(c.description ? { description: c.description.slice(0, 300) } : {}),
      },
    })),
  };
}

export default async function HomePage({ searchParams }: { searchParams: Promise<{ q?: string | string[] }> }) {
  // The navbar search sends visitors here as /?q=…
  const q = (await searchParams).q;
  const query = (Array.isArray(q) ? q[0] : q)?.trim().slice(0, 200) || "";
  // getServerMe is cached per request: the layout's call is reused.
  const meP = getServerMe();
  const [contests, overview, me, profile] = await Promise.all([
    getServerContests(),
    getServerPlatformOverview(),
    meP,
    meP.then((m) => (m?.wiki_username ? getServerUserProfile(m.wiki_username) : null)),
  ]);

  const jsonLd = contestsJsonLd(contests);

  // key: a new search from the navbar starts a fresh filter state.
  return (
    <>
      {jsonLd && (
        <script
          type="application/ld+json"
          // "<" escaped so a contest name cannot close the script element.
          dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd).replace(/</g, "\\u003c") }}
        />
      )}
      <HomeClient key={query} initialContests={contests} initialOverview={overview} initialQuery={query} initialMe={me} initialProfile={profile} />
    </>
  );
}
