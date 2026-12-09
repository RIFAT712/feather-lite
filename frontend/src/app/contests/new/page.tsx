import type { Metadata } from "next";
import NewContestClient from "./NewContestClient";
import { getServerMe } from "@/lib/server-api";

export const dynamic = "force-dynamic";
export const revalidate = 0;

export const metadata: Metadata = {
  title: "Create contest",
  robots: { index: false, follow: false },
};

export default async function NewContestPage() {
  return <NewContestClient initialMe={await getServerMe()} />;
}
