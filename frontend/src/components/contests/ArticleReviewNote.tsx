"use client";

import { CheckCircle2, MessageSquare, XCircle } from "lucide-react";
import { useI18n } from "@/i18n/I18nContext";

/** A jury decision in either shape the API sends (article list or contest user profile). */
export type ReviewLike = {
  reviewer_username?: string;
  jury?: string;
  status?: string;
  decision?: string;
  comment?: string;
  timestamp?: string;
  reviewed_at?: string;
};

/**
 * The latest jury decision on an article (accepted or rejected; skips are
 * not decisions), with the jury member, the date and the full comment.
 * Picks the latest by time, because the article list sends reviews oldest
 * first and the contest user profile newest first.
 */
export default function ArticleReviewNote({ reviews }: { reviews?: ReviewLike[] | null }) {
  const { t, formatDate } = useI18n();
  const latest = (reviews || [])
    .map((r) => ({
      jury: r.reviewer_username || r.jury || "",
      decision: r.status || r.decision || "",
      comment: (r.comment || "").trim(),
      at: r.timestamp || r.reviewed_at || "",
    }))
    .filter((r) => r.decision === "accepted" || r.decision === "rejected")
    .sort((a, b) => (a.at < b.at ? 1 : a.at > b.at ? -1 : 0))[0];
  if (!latest) return null;

  const accepted = latest.decision === "accepted";
  const Icon = accepted ? CheckCircle2 : XCircle;
  const date = latest.at ? formatDate(latest.at, { day: "numeric", month: "short", year: "numeric" }) : "";

  return (
    <div className="mt-1 space-y-0.5 text-[11px] leading-snug text-muted-foreground whitespace-normal">
      <div className="flex flex-wrap items-center gap-x-1 gap-y-0.5">
        <Icon className={`h-3 w-3 shrink-0 ${accepted ? "text-foreground" : "text-muted-foreground"}`} aria-hidden="true" />
        <span className="break-words">
          {t(accepted ? "feather-review-note-accepted" : "feather-review-note-rejected", latest.jury || "—")}
        </span>
        {date && <span>· {date}</span>}
      </div>
      {latest.comment && (
        <p className="flex items-start gap-1 text-foreground/85">
          <MessageSquare className="mt-[2px] h-3 w-3 shrink-0 text-muted-foreground" aria-hidden="true" />
          <span className="min-w-0 break-words whitespace-pre-line">{latest.comment}</span>
        </p>
      )}
    </div>
  );
}
