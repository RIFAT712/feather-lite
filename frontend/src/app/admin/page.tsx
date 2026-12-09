import type { Metadata } from "next";
import AdminClient from "./AdminClient";
import { getServerAdminContests, getServerAdminOverview, getServerMe } from "@/lib/server-api";

export const dynamic = "force-dynamic";
export const revalidate = 0;

export const metadata: Metadata = {
  title: "Admin",
  robots: { index: false, follow: false },
};

export default async function AdminPage() {
  const me = await getServerMe();
  const isAdmin = Boolean(me && (me.role === "owner" || me.role === "admin" || me.is_owner || me.is_admin));
  // The API enforces admin rights; these only prefill the page for admins.
  const [overview, contests] = isAdmin
    ? await Promise.all([getServerAdminOverview(), getServerAdminContests()])
    : [null, null];
  return <AdminClient initialMe={me} initialOverview={overview} initialContests={contests} />;
}
