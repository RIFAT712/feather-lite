import { Metadata } from "next";
import { getServerContests, getServerPlatformOverview } from "@/lib/server-api";
import HomeClient from "./HomeClient";

export const dynamic = "force-dynamic";
export const revalidate = 0;

export const metadata: Metadata = {
  title: { absolute: "Feather — Wikimedia article contests" },
  alternates: { canonical: "/" },
  description: "High-throughput Wiki Article Contest Management and Judging Platform for Wikimedia projects.",
};

export default async function HomePage({ searchParams }: { searchParams: Promise<{ q?: string | string[] }> }) {
  // The navbar search sends visitors here as /?q=…
  const q = (await searchParams).q;
  const query = (Array.isArray(q) ? q[0] : q)?.trim().slice(0, 200) || "";
  const [contests, overview] = await Promise.all([
    getServerContests(),
    getServerPlatformOverview(),
  ]);

  // key: a new search from the navbar starts a fresh filter state.
  return <HomeClient key={query} initialContests={contests} initialOverview={overview} initialQuery={query} />;
}
