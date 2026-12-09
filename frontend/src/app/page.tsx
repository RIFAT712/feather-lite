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

export default async function HomePage() {
  const [contests, overview] = await Promise.all([
    getServerContests(),
    getServerPlatformOverview(),
  ]);

  return <HomeClient initialContests={contests} initialOverview={overview} />;
}
