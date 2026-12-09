import type { MetadataRoute } from "next";

// Built per request: the contest list lives in the API, which is not running
// while Toolforge builds the image.
export const dynamic = "force-dynamic";

const INTERNAL_API_URL = process.env.INTERNAL_API_URL || "http://127.0.0.1:8081";
const PUBLIC = new Set(["active", "upcoming", "ended"]);

type SitemapContest = { code: string; status: string; is_umbrella?: boolean; is_draft?: boolean; end_date?: string };

async function getJSON<T>(path: string): Promise<T | null> {
  try {
    const res = await fetch(`${INTERNAL_API_URL}${path}`, { cache: "no-store" });
    return res.ok ? ((await res.json()) as T) : null;
  } catch {
    return null;
  }
}

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const baseUrl = process.env.NEXT_PUBLIC_APP_URL || "https://feather.toolforge.org";
  const contests = (await getJSON<SitemapContest[]>("/api/contests")) || [];

  // Community editions of a campaign are only listed on the campaign itself.
  const editions = await Promise.all(
    contests
      .filter((c) => c.is_umbrella)
      .map(async (c) => (await getJSON<{ sub_contests?: SitemapContest[] }>(`/api/contests/${encodeURIComponent(c.code)}`))?.sub_contests || [])
  );

  const entries: MetadataRoute.Sitemap = [
    { url: baseUrl, changeFrequency: "daily", priority: 1 },
    { url: `${baseUrl}/license`, changeFrequency: "yearly", priority: 0.2 },
  ];
  for (const c of [...contests, ...editions.flat()]) {
    if (!PUBLIC.has(c.status) || c.is_draft) continue;
    const path = `${baseUrl}/contests/${encodeURIComponent(c.code)}`;
    const freq = c.status === "ended" ? "monthly" : "daily";
    entries.push({ url: path, changeFrequency: freq, priority: c.status === "ended" ? 0.5 : 0.8 });
    entries.push({ url: `${path}/stats`, changeFrequency: freq, priority: 0.4 });
  }
  return entries;
}
