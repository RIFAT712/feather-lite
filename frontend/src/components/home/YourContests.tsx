"use client";

// Hero strip for a signed-in user: the running contests they entered or judge,
// each with their own count and the next thing to do there.
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, Send, ShieldCheck } from "lucide-react";
import { fetchUserProfile, type GlobalUserProfile } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";

const MAX = 4;

export default function YourContests({ username }: { username: string }) {
  const { t, n } = useI18n();
  const { data } = useQuery<GlobalUserProfile>({
    queryKey: ["userProfile", username],
    queryFn: () => fetchUserProfile(username),
  });
  if (!data) return null;

  const now = Date.now();
  const running = (end?: string) => !end || new Date(end).getTime() > now;
  const rows = [
    ...(data.judged_contests || []).filter((c) => running(c.end_date)).map((c) => ({
      key: `j-${c.code}`,
      name: c.name,
      detail: t("feather-home-your-reviewed", n(c.stats?.total || 0)),
      href: `/contests/${c.code}/review`,
      action: t("feather-contest-action-review"),
      Icon: ShieldCheck,
    })),
    ...(data.participated_contests || []).filter((c) => running(c.end_date)).map((c) => ({
      key: `p-${c.code}`,
      name: c.name,
      detail: t("feather-home-your-submitted", n(c.articles?.length || 0)),
      href: `/contests/${c.code}/submit`,
      action: t("feather-contest-action-submit"),
      Icon: Send,
    })),
  ].slice(0, MAX);

  if (!rows.length) return null;

  return (
    <div className="mt-6">
      <h2 className="text-sm font-medium text-muted-foreground">{t("feather-home-your-contests")}</h2>
      <ul className="mt-2 grid gap-2">
        {rows.map(({ key, name, detail, href, action, Icon }) => (
          <li key={key}>
            <Link
              href={href}
              className="group flex items-center gap-3 rounded-lg bg-background/80 px-3 py-2.5 ring-1 ring-border/70 shadow-xs backdrop-blur-sm transition-shadow hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-accent text-accent-foreground">
                <Icon className="h-4 w-4" aria-hidden="true" />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium text-foreground">{name}</span>
                <span className="block text-xs text-muted-foreground">{detail}</span>
              </span>
              <span className="hidden sm:inline-flex items-center gap-1 text-xs font-medium text-foreground">
                {action}
                <ArrowRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5 rtl:rotate-180" aria-hidden="true" />
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
