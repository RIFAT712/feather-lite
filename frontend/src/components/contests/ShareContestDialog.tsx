"use client";

// Share dialog for a contest: link preview, copy link, social links and an on-wiki
// announcement snippet. Moved out of ContestDashboardClient so every contest page can open it.
import { useCallback, useMemo, useState } from "react";
import { Calendar, Check, Copy, FileCode, Share2 } from "lucide-react";
import { toast } from "sonner";
import { useI18n } from "@/i18n/I18nContext";
import type { Contest } from "@/lib/api";
import { formatDateDDMMYYYYTz } from "@/lib/time";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

export default function ShareContestDialog({
  contest,
  code,
  open,
  onOpenChange,
}: {
  contest: Contest;
  code: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, n, locale } = useI18n();
  const formatDateDDMMYYYY = useCallback(
    (dateStr: string) => (dateStr ? formatDateDDMMYYYYTz(dateStr, contest?.wiki_tz || "UTC", locale) : ""),
    [contest?.wiki_tz, locale]
  );

  const [copiedShareLink, setCopiedShareLink] = useState(false);
  const [copiedWikitextAnnouncement, setCopiedWikitextAnnouncement] = useState(false);

  // Computed share URL
  const shareUrl = useMemo(() => {
    if (typeof window !== "undefined" && window.location.origin) {
      return `${window.location.origin}/contests/${code}`;
    }
    return `https://feather.toolforge.org/contests/${code}`;
  }, [code]);

  // Social share URLs
  const whatsappShareUrl = useMemo(() => {
    const text = `${contest?.name || "Feather Contest"}\n${shareUrl}`;
    return `https://api.whatsapp.com/send?text=${encodeURIComponent(text)}`;
  }, [contest?.name, shareUrl]);

  const telegramShareUrl = useMemo(() => {
    return `https://t.me/share/url?url=${encodeURIComponent(shareUrl)}&text=${encodeURIComponent(contest?.name || "Feather Contest")}`;
  }, [contest?.name, shareUrl]);

  const twitterShareUrl = useMemo(() => {
    const text = `${contest?.name || "Feather Contest"} on Feather (@Wikimedia)`;
    return `https://twitter.com/intent/tweet?text=${encodeURIComponent(text)}&url=${encodeURIComponent(shareUrl)}`;
  }, [contest?.name, shareUrl]);

  const facebookShareUrl = useMemo(() => {
    return `https://www.facebook.com/sharer/sharer.php?u=${encodeURIComponent(shareUrl)}`;
  }, [shareUrl]);

  // Wikitext announcement snippet for Wikipedia community pages
  const wikitextAnnouncement = useMemo(() => {
    const contestName = contest?.name || "Contest";
    const startDate = formatDateDDMMYYYY(contest?.start_date || "");
    const endDate = formatDateDDMMYYYY(contest?.end_date || "");
    if (locale === "bn") {
      return `== ${contestName} শুরু হয়েছে! ==\nসুপ্রিয় উইকিপিডিয়ান,\n\n[${shareUrl} ${contestName}]${startDate && endDate ? ` (${startDate} — ${endDate})` : ""} শুরু হয়েছে। প্রতিযোগিতায় অংশগ্রহণ করতে, বিস্তারিত নিয়মাবলী জানতে এবং আপনার নিবন্ধ জমা দিতে দয়া করে [${shareUrl} ফেদার প্রতিযোগিতা ড্যাশবোর্ডে] যান।\n\nসকলের সক্রিয় অংশগ্রহণ ও সাফল্য কামনা করছি। ~~~~`;
    }
    return `== ${contestName} has started! ==\nDear Wikipedians,\n\n[${shareUrl} ${contestName}]${startDate && endDate ? ` (${startDate} — ${endDate})` : ""} is now underway. To participate, review contest guidelines, and submit your eligible articles, please visit the [${shareUrl} Feather contest dashboard].\n\nHappy editing! ~~~~`;
  }, [contest?.name, contest?.start_date, contest?.end_date, formatDateDDMMYYYY, shareUrl, locale]);

  const handleCopyShareLink = async () => {
    try {
      await navigator.clipboard.writeText(shareUrl);
      setCopiedShareLink(true);
      toast.success(t("feather-contest-share-copied"));
      setTimeout(() => setCopiedShareLink(false), 2000);
    } catch {
      toast.error(t("feather-copy-failed"));
    }
  };

  const handleCopyWikitextAnnouncement = async () => {
    try {
      await navigator.clipboard.writeText(wikitextAnnouncement);
      setCopiedWikitextAnnouncement(true);
      toast.success(t("feather-contest-share-wikitext-copied"));
      setTimeout(() => setCopiedWikitextAnnouncement(false), 2000);
    } catch {
      toast.error(t("feather-copy-failed"));
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl sm:max-w-2xl max-h-[90vh] overflow-y-auto p-4 sm:p-6">
        <DialogHeader className="pb-2">
          <DialogTitle className="text-lg sm:text-xl font-bold flex items-center gap-2">
            <Share2 className="h-5 w-5 text-primary shrink-0" />
            <span>{t("feather-contest-share-modal-title")}</span>
          </DialogTitle>
          <DialogDescription className="text-xs sm:text-sm text-muted-foreground leading-relaxed">
            {t("feather-contest-share-modal-desc")}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-5 py-2">
          {/* 1. Realistic Social Link Preview Card Mockup */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between text-xs font-semibold text-muted-foreground uppercase tracking-wider">
              <span>{t("feather-contest-share-preview-card-title")}</span>
              <span className="text-[10px] font-mono lowercase opacity-70">1200 × 630</span>
            </div>

            <div className="rounded-xl border border-border/80 bg-zinc-950 overflow-hidden shadow-md">
              {/* Visual OG Banner Canvas */}
              <div className="relative p-5 sm:p-6 bg-gradient-to-br from-zinc-900 via-zinc-950 to-zinc-900 border-b border-border/60 overflow-hidden min-h-[170px] flex flex-col justify-between">
                {/* Subtle decorative glow circles */}
                <div className="absolute -top-12 -right-12 w-44 h-44 rounded-full bg-blue-500/15 blur-2xl pointer-events-none" />
                <div className="absolute -bottom-12 -left-8 w-44 h-44 rounded-full bg-emerald-500/15 blur-2xl pointer-events-none" />

                {/* Brand & Pills Header */}
                <div className="relative z-10 flex items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <div className="w-6 h-6 rounded-md bg-blue-600 flex items-center justify-center font-bold text-white text-xs">
                      F
                    </div>
                    <span className="font-extrabold text-white text-sm tracking-tight">Feather</span>
                    <span className="text-[11px] text-zinc-400 hidden sm:inline">• Wikimedia Contest</span>
                  </div>

                  <div className="flex items-center gap-1.5">
                    <span className="text-[11px] font-mono uppercase px-2 py-0.5 rounded-full bg-zinc-800 border border-zinc-700 text-zinc-300 font-semibold">
                      {contest.wiki_dbname || "WIKIPEDIA"}
                    </span>
                    <span
                      className={`text-[11px] font-bold uppercase px-2 py-0.5 rounded-full border ${
                        contest.status === "active"
                          ? "bg-emerald-500/20 text-emerald-400 border-emerald-500/30"
                          : "bg-zinc-800 text-zinc-400 border-zinc-700"
                      }`}
                    >
                      {contest.status === "active" ? "ACTIVE" : contest.status.toUpperCase()}
                    </span>
                  </div>
                </div>

                {/* Title & Description in Canvas */}
                <div className="relative z-10 my-3 space-y-1">
                  <h3 className="text-base sm:text-xl font-extrabold text-white tracking-tight line-clamp-2 leading-snug">
                    {contest.name}
                  </h3>
                  {contest.description && (
                    <p className="text-xs text-zinc-400 line-clamp-1 leading-normal">
                      {contest.description}
                    </p>
                  )}
                </div>

                {/* Bottom Strip */}
                <div className="relative z-10 flex items-center justify-between text-xs text-zinc-400 pt-2 border-t border-zinc-800/80 font-mono">
                  <span className="text-[11px] inline-flex items-center gap-1.5">
                    <Calendar className="h-3 w-3 text-zinc-400" />
                    <span>{formatDateDDMMYYYY(contest.start_date)} — {formatDateDDMMYYYY(contest.end_date)}</span>
                  </span>
                  <span className="text-[11px] text-zinc-300 bg-zinc-800/80 px-2 py-0.5 rounded border border-zinc-700">
                    {n(contest.total_articles || 0)} {locale === "bn" ? "নিবন্ধ" : "articles"}
                  </span>
                </div>
              </div>

              {/* Social Card Info Strip (URL + Meta snippet) */}
              <div className="p-3 bg-zinc-900/90 text-xs space-y-0.5">
                <div className="text-[11px] font-mono uppercase tracking-wider text-muted-foreground/80">
                  feather.toolforge.org
                </div>
                <div className="font-bold text-foreground text-xs sm:text-sm line-clamp-1">
                  {contest.name} — Feather
                </div>
                <div className="text-[11px] text-muted-foreground line-clamp-1">
                  {contest.description || "Wikimedia Article Contest Dashboard"}
                </div>
              </div>
            </div>
          </div>

          {/* 2. Quick Copy URL Box */}
          <div className="space-y-1.5">
            <label className="text-xs font-semibold text-foreground">
              {t("feather-contest-share-url-label")}
            </label>
            <div className="flex items-center gap-2">
              <Input
                value={shareUrl}
                readOnly
                className="font-mono text-xs bg-muted/40 selection:bg-primary/20"
              />
              <Button
                onClick={handleCopyShareLink}
                size="sm"
                className="gap-1.5 shrink-0 cursor-pointer font-medium"
              >
                {copiedShareLink ? <Check className="h-4 w-4 text-emerald-400" /> : <Copy className="h-4 w-4" />}
                <span>{copiedShareLink ? t("feather-contest-share-copied") : t("feather-contest-share-copy-btn")}</span>
              </Button>
            </div>
          </div>

          {/* 3. Direct 1-Click Social Sharing */}
          <div className="space-y-2">
            <label className="text-xs font-semibold text-foreground">
              {t("feather-contest-share-socials-label")}
            </label>
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
              {/* WhatsApp */}
              <a
                href={whatsappShareUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center justify-center gap-2 p-2.5 rounded-lg border border-border/80 bg-card hover:bg-emerald-500/10 hover:border-emerald-500/40 text-xs font-medium text-foreground hover:text-emerald-500 transition-all cursor-pointer shadow-2xs"
              >
                <svg className="h-4 w-4 fill-current text-emerald-500" viewBox="0 0 24 24">
                  <path d="M12.031 6.172c-3.181 0-5.767 2.586-5.768 5.766-.001 1.298.38 2.27 1.019 3.287l-.711 2.598 2.669-.699c.969.54 1.777.72 2.791.72 3.181 0 5.767-2.587 5.768-5.766.001-3.187-2.575-5.77-5.768-5.771zm3.392 8.244c-.144.405-.837.774-1.17.824-.299.045-.677.063-1.092-.069-.252-.08-.575-.187-.988-.365-1.739-.751-2.874-2.502-2.961-2.617-.087-.116-.708-.94-.708-1.793s.448-1.273.607-1.446c.159-.173.346-.217.462-.217l.332.007c.106.005.249-.04.39.298.144.347.491 1.2.534 1.287.043.087.072.188.014.304-.058.116-.087.188-.173.289l-.26.304c-.087.086-.177.18-.076.354.101.174.449.741.964 1.201.662.591 1.221.774 1.394.86.173.086.275.072.376-.044.101-.116.433-.506.549-.68.116-.173.231-.145.39-.086s1.011.477 1.184.564.289.13.332.202c.045.072.045.419-.099.824zm-3.392-10.416c-4.281 0-7.763 3.482-7.763 7.763 0 1.488.423 2.88 1.157 4.067l-1.225 4.475 4.59-1.204c1.139.689 2.476 1.085 3.901 1.085 4.281 0 7.763-3.482 7.763-7.763 0-4.281-3.482-7.763-7.763-7.763z" />
                </svg>
                <span>{t("feather-contest-share-whatsapp")}</span>
              </a>

              {/* Telegram */}
              <a
                href={telegramShareUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center justify-center gap-2 p-2.5 rounded-lg border border-border/80 bg-card hover:bg-sky-500/10 hover:border-sky-500/40 text-xs font-medium text-foreground hover:text-sky-500 transition-all cursor-pointer shadow-2xs"
              >
                <svg className="h-4 w-4 fill-current text-sky-500" viewBox="0 0 24 24">
                  <path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm4.64 6.8c-.15 1.58-.8 5.42-1.13 7.19-.14.75-.42 1-.68 1.03-.58.05-1.02-.38-1.58-.75-.88-.58-1.38-.94-2.23-1.5-.99-.65-.35-1.01.22-1.59.15-.15 2.71-2.48 2.76-2.69a.2.2 0 00-.05-.18c-.06-.05-.14-.03-.21-.02-.09.02-1.49.95-4.22 2.79-.4.27-.76.41-1.08.4-.36-.01-1.04-.2-1.55-.37-.63-.2-1.12-.31-1.08-.66.02-.18.27-.36.75-.55 2.92-1.27 4.86-2.11 5.83-2.51 2.78-1.16 3.35-1.36 3.73-1.36.08 0 .27.02.39.12.1.08.13.19.14.27-.01.06.01.24 0 .38z" />
                </svg>
                <span>{t("feather-contest-share-telegram")}</span>
              </a>

              {/* X / Twitter */}
              <a
                href={twitterShareUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center justify-center gap-2 p-2.5 rounded-lg border border-border/80 bg-card hover:bg-foreground/5 hover:border-foreground/30 text-xs font-medium text-foreground transition-all cursor-pointer shadow-2xs"
              >
                <svg className="h-4 w-4 fill-current" viewBox="0 0 24 24">
                  <path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231zm-1.161 17.52h1.833L7.084 4.126H5.117z" />
                </svg>
                <span>{t("feather-contest-share-twitter")}</span>
              </a>

              {/* Facebook */}
              <a
                href={facebookShareUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center justify-center gap-2 p-2.5 rounded-lg border border-border/80 bg-card hover:bg-blue-600/10 hover:border-blue-600/40 text-xs font-medium text-foreground hover:text-blue-600 transition-all cursor-pointer shadow-2xs"
              >
                <svg className="h-4 w-4 fill-current text-blue-600" viewBox="0 0 24 24">
                  <path d="M24 12.073c0-6.627-5.373-12-12-12s-12 5.373-12 12c0 5.99 4.388 10.954 10.125 11.854v-8.385H7.078v-3.47h3.047V9.43c0-3.007 1.792-4.669 4.533-4.669 1.312 0 2.686.235 2.686.235v2.953H15.83c-1.491 0-1.956.925-1.956 1.874v2.25h3.328l-.532 3.47h-2.796v8.385C19.612 23.027 24 18.062 24 12.073z" />
                </svg>
                <span>{t("feather-contest-share-facebook")}</span>
              </a>
            </div>
          </div>

          {/* 4. Wikipedia Wikitext Announcement Snippet */}
          <div className="space-y-1.5 pt-2 border-t border-border/60">
            <div className="flex items-center justify-between">
              <label className="text-xs font-semibold text-foreground flex items-center gap-1.5">
                <FileCode className="h-3.5 w-3.5 text-primary" />
                <span>{t("feather-contest-share-wikitext-tab")}</span>
              </label>
              <Button
                variant="outline"
                size="sm"
                onClick={handleCopyWikitextAnnouncement}
                className="h-7 text-xs gap-1.5 cursor-pointer font-medium"
              >
                {copiedWikitextAnnouncement ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
                <span>{copiedWikitextAnnouncement ? t("feather-contest-share-wikitext-copied") : t("feather-contest-share-wikitext-copy")}</span>
              </Button>
            </div>
            <p className="text-[11px] text-muted-foreground">
              {t("feather-contest-share-wikitext-desc")}
            </p>
            <pre className="p-3 rounded-lg bg-muted/50 border border-border/80 text-[11px] font-mono leading-relaxed whitespace-pre-wrap max-h-32 overflow-y-auto select-all text-foreground/90">
              {wikitextAnnouncement}
            </pre>
          </div>
        </div>

        <DialogFooter className="pt-2 border-t border-border/60">
          <Button
            variant="outline"
            size="sm"
            onClick={() => onOpenChange(false)}
            className="cursor-pointer"
          >
            {t("feather-modal-close")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
