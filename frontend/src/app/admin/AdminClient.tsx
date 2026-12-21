"use client";

import React, { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  fetchMe,
  fetchAdminOverview,
  fetchAdminContests,
  approveContest,
  rejectContest,
  deleteContest,
  restoreContest,
  Contest,
  AdminOverview,
  UserSession,
} from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import { getProjectMeta, getWikiInfo } from "@/lib/wikis";
import { contestPhase, ContestPhase, DateRange, EmptyState, PageHeader, StatusBadge } from "@/components/feather/ui";
import UserBadge from "@/components/users/UserBadge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
} from "@/components/ui/dropdown-menu";
import { ChevronDown, Loader2, MoreHorizontal, Plus, RotateCcw, Search, ShieldAlert, Trash2 } from "lucide-react";
import { toast } from "sonner";

type Filter = "all" | Extract<ContestPhase, "active" | "upcoming" | "ended" | "pending" | "rejected" | "deleted">;

const FILTERS: { value: Filter; key: string }[] = [
  { value: "all", key: "feather-admin-filter-all" },
  { value: "active", key: "feather-contest-status-active" },
  { value: "upcoming", key: "feather-contest-status-upcoming" },
  { value: "ended", key: "feather-contest-status-ended" },
  { value: "pending", key: "feather-contest-status-pending-approval" },
  { value: "rejected", key: "feather-admin-status-rejected" },
  { value: "deleted", key: "feather-admin-status-deleted" },
];

export default function AdminClient({
  initialMe,
  initialOverview,
  initialContests,
}: {
  initialMe: UserSession | null;
  initialOverview: AdminOverview | null;
  initialContests: Contest[] | null;
}) {
  const { t, n, locale, formatDate } = useI18n();
  const queryClient = useQueryClient();
  const router = useRouter();

  const [searchQuery, setSearchQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [contestToDelete, setContestToDelete] = useState<Contest | null>(null);
  const [contestToReject, setContestToReject] = useState<Contest | null>(null);
  const [rejectionReason, setRejectionReason] = useState("");
  // Codes with a request in flight, so each row has its own spinner.
  const [busy, setBusy] = useState<Set<string>>(() => new Set());

  const { data: me, isLoading: userLoading } = useQuery({
    queryKey: ["me"],
    queryFn: fetchMe,
    initialData: initialMe ?? undefined,
  });

  const isOwner = me?.role === "owner" || Boolean((me as any)?.is_owner);
  const isAdmin = isOwner || me?.role === "admin" || Boolean((me as any)?.is_admin);

  const canDeleteContest = (c: Contest) => {
    if (isOwner) return true;
    if (me?.user_id && c.created_by_id === me.user_id) return true;
    const myLower = me?.wiki_username?.trim().toLowerCase();
    if (myLower && c.created_by_username && c.created_by_username.trim().toLowerCase() === myLower) return true;
    if (myLower && c.organizers?.some((o) => (o || "").trim().toLowerCase() === myLower)) return true;
    return false;
  };

  const { data: overview } = useQuery<AdminOverview>({
    queryKey: ["adminOverview"],
    queryFn: fetchAdminOverview,
    enabled: isAdmin,
    initialData: initialOverview ?? undefined,
  });

  const { data: contests } = useQuery<Contest[]>({
    queryKey: ["adminContests"],
    queryFn: () => fetchAdminContests("all"),
    enabled: isAdmin,
    initialData: initialContests ?? undefined,
  });

  const wikiName = (dbname: string) => {
    const info = getWikiInfo(dbname);
    const meta = getProjectMeta(dbname);
    return info?.nativeName || info?.englishName || (locale === "bn" ? meta.nativeName : meta.name);
  };

  /** Runs one request for one contest, then refreshes every view of it. */
  const run = async (code: string, request: () => Promise<unknown>, successKey: string, failKey: string) => {
    setBusy((s) => new Set(s).add(code));
    try {
      await request();
      toast.success(t(successKey));
      queryClient.invalidateQueries({ queryKey: ["adminOverview"] });
      queryClient.invalidateQueries({ queryKey: ["adminContests"] });
      queryClient.invalidateQueries({ queryKey: ["contests"] });
      queryClient.invalidateQueries({ queryKey: ["contest", code] });
      router.refresh();
      return true;
    } catch (err: any) {
      toast.error(err?.error || err?.message || t(failKey));
      return false;
    } finally {
      setBusy((s) => {
        const next = new Set(s);
        next.delete(code);
        return next;
      });
    }
  };

  const withPhase = useMemo(
    () => (contests || []).map((c) => ({ c, phase: contestPhase(c) })),
    [contests]
  );
  const pending = withPhase.filter((x) => x.phase === "pending").map((x) => x.c);
  const running = withPhase.filter((x) => x.phase === "active").length;

  const filtered = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return withPhase
      .filter(({ c, phase }) => {
        if (filter !== "all" && phase !== filter) return false;
        if (!q) return true;
        return [c.name, c.code, c.created_by_username || "", c.wiki_dbname, wikiName(c.wiki_dbname)].some((s) =>
          s.toLowerCase().includes(q)
        );
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [withPhase, filter, searchQuery, locale]);

  if (userLoading) {
    return (
      <div className="container mx-auto flex max-w-7xl items-center justify-center gap-2 px-4 py-24 text-sm text-muted-foreground sm:px-6 lg:px-8">
        <Loader2 className="size-4 animate-spin" aria-hidden="true" />
        {t("feather-admin-checking")}
      </div>
    );
  }

  if (!isAdmin) {
    return (
      <div className="container mx-auto max-w-xl px-4 py-20">
        <EmptyState
          icon={ShieldAlert}
          title={t("feather-admin-access-denied-title")}
          description={t("feather-admin-access-denied-desc")}
          action={
            <Link href="/" className={buttonVariants({ variant: "outline" })}>
              {t("feather-nav-home")}
            </Link>
          }
        />
      </div>
    );
  }

  const filterLabel = t(FILTERS.find((f) => f.value === filter)!.key);

  return (
    <div className="container mx-auto max-w-7xl space-y-8 px-4 py-5 sm:px-6 sm:py-6 lg:px-8">
      <div className="space-y-3">
        <PageHeader
          title={t("feather-admin-title")}
          actions={
            <Link href="/contests/new" className={buttonVariants({ variant: "outline", className: "h-10 sm:h-8" })}>
              <Plus aria-hidden="true" />
              {t("feather-nav-create-contest")}
            </Link>
          }
        />
        <p className="text-sm text-muted-foreground">
          {t(
            "feather-admin-summary",
            n(contests?.length ?? 0),
            n(running),
            n(pending.length),
            n(overview?.total_articles ?? 0),
            n(overview?.total_users ?? 0)
          )}
        </p>
      </div>

      {pending.length > 0 && (
        <section aria-labelledby="admin-pending-h" className="space-y-3">
          <h2 id="admin-pending-h" className="text-lg font-semibold tracking-tight">
            {t("feather-admin-awaiting-title", pending.length)}
          </h2>
          <ul className="divide-y divide-border rounded-lg border border-border bg-card">
            {pending.map((c) => {
              const isBusy = busy.has(c.code);
              return (
                <li key={c.code} className="flex flex-col gap-3 p-4 sm:flex-row sm:items-start sm:justify-between">
                  <div className="min-w-0 space-y-1">
                    <Link href={`/contests/${c.code}`} className="font-medium break-words hover:text-primary hover:underline">
                      <bdi>{c.name}</bdi>
                    </Link>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
                      <span className="break-words">{wikiName(c.wiki_dbname)}</span>
                      <DateRange start={c.start_date} end={c.end_date} tz={c.wiki_tz} />
                      {c.created_by_username && <UserBadge username={c.created_by_username} />}
                    </div>
                    {c.description && (
                      <p className="line-clamp-2 max-w-prose text-sm break-words text-muted-foreground">{c.description}</p>
                    )}
                  </div>
                  <div className="flex shrink-0 gap-2">
                    <Button
                      className="h-10 flex-1 sm:h-8 sm:flex-none"
                      disabled={isBusy}
                      onClick={() =>
                        run(c.code, () => approveContest(c.code), "feather-admin-approved-success", "feather-admin-approve-failed")
                      }
                    >
                      {isBusy && <Loader2 className="animate-spin" aria-hidden="true" />}
                      {t("feather-admin-approve")}
                    </Button>
                    <Button
                      variant="outline"
                      className="h-10 flex-1 sm:h-8 sm:flex-none"
                      disabled={isBusy}
                      onClick={() => {
                        setContestToReject(c);
                        setRejectionReason("");
                      }}
                    >
                      {t("feather-admin-reject")}
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        </section>
      )}

      <section aria-labelledby="admin-contests-h" className="space-y-3">
        <h2 id="admin-contests-h" className="text-lg font-semibold tracking-tight">
          {t("feather-admin-contests-title")}
        </h2>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <div className="relative w-full sm:w-80">
            <Search className="pointer-events-none absolute top-1/2 start-2.5 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
            <Input
              type="search"
              aria-label={t("feather-admin-search-label")}
              placeholder={t("feather-admin-search-placeholder")}
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="h-10 bg-background ps-8 inset-shadow-well sm:h-8"
            />
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger
              data-slot="button"
              className={buttonVariants({ variant: "outline", className: "h-10 justify-between gap-1.5 sm:h-8" })}
            >
              {t("feather-admin-filter-status", filterLabel)}
              <ChevronDown className="opacity-60" aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-48">
              <DropdownMenuRadioGroup value={filter} onValueChange={(v) => setFilter(v as Filter)}>
                {FILTERS.map((f) => (
                  <DropdownMenuRadioItem key={f.value} value={f.value}>
                    {t(f.key)}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>

        {filtered.length === 0 ? (
          <EmptyState icon={Search} title={t("feather-admin-no-match")} />
        ) : (
          <div className="overflow-x-auto rounded-lg border border-border bg-card">
            <Table>
              <TableHeader>
                <TableRow className="bg-muted/40 hover:bg-transparent">
                  <TableHead className="text-xs">{t("feather-admin-col-title")}</TableHead>
                  <TableHead className="hidden text-xs md:table-cell">{t("feather-admin-col-wiki")}</TableHead>
                  <TableHead className="text-xs">{t("feather-contest-col-status")}</TableHead>
                  <TableHead className="hidden text-xs md:table-cell">{t("feather-admin-col-creator")}</TableHead>
                  <TableHead className="hidden text-end text-xs md:table-cell">{t("feather-admin-col-accepted")}</TableHead>
                  <TableHead className="hidden text-xs md:table-cell">{t("feather-admin-col-created")}</TableHead>
                  <TableHead className="w-12">
                    <span className="sr-only">{t("feather-admin-col-actions")}</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filtered.map(({ c, phase }) => {
                  const isBusy = busy.has(c.code);
                  const canDelete = phase !== "deleted" && canDeleteContest(c);
                  return (
                    <TableRow key={c.code}>
                      <TableCell className="max-w-[360px] whitespace-normal md:min-w-[200px]">
                        <Link href={`/contests/${c.code}`} className="text-sm font-medium break-words hover:text-primary hover:underline">
                          <bdi>{c.name}</bdi>
                        </Link>
                        <div className="text-xs text-muted-foreground md:hidden">{wikiName(c.wiki_dbname)}</div>
                      </TableCell>
                      <TableCell className="hidden text-sm text-muted-foreground md:table-cell">{wikiName(c.wiki_dbname)}</TableCell>
                      <TableCell>
                        <StatusBadge phase={phase} />
                      </TableCell>
                      <TableCell className="hidden text-sm md:table-cell">
                        {c.created_by_username ? <UserBadge username={c.created_by_username} /> : <span className="text-muted-foreground">—</span>}
                      </TableCell>
                      <TableCell className="hidden text-end text-sm tabular-nums md:table-cell">
                        {t("feather-admin-accepted-of-total", n(c.accepted_articles ?? 0), n(c.total_articles ?? 0))}
                      </TableCell>
                      <TableCell className="hidden text-sm whitespace-nowrap text-muted-foreground tabular-nums md:table-cell">
                        {c.created_at ? formatDate(c.created_at, { dateStyle: "medium" }) : "—"}
                      </TableCell>
                      <TableCell className="text-end">
                        {(canDelete || phase === "deleted") && (
                          <DropdownMenu>
                            <DropdownMenuTrigger
                              disabled={isBusy}
                              aria-label={t("feather-admin-row-actions", c.name)}
                              className={buttonVariants({ variant: "ghost", size: "icon", className: "size-10 sm:size-8" })}
                            >
                              {isBusy ? <Loader2 className="animate-spin" aria-hidden="true" /> : <MoreHorizontal aria-hidden="true" />}
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end" className="w-44">
                              {phase === "deleted" ? (
                                <DropdownMenuItem
                                  onClick={() =>
                                    run(c.code, () => restoreContest(c.code), "feather-admin-restored-success", "feather-admin-restore-failed")
                                  }
                                >
                                  <RotateCcw aria-hidden="true" />
                                  {t("feather-admin-restore")}
                                </DropdownMenuItem>
                              ) : (
                                <DropdownMenuItem variant="destructive" onClick={() => setContestToDelete(c)}>
                                  <Trash2 aria-hidden="true" />
                                  {t("feather-admin-delete")}
                                </DropdownMenuItem>
                              )}
                            </DropdownMenuContent>
                          </DropdownMenu>
                        )}
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </div>
        )}
      </section>

      <Dialog open={!!contestToDelete} onOpenChange={(open) => !open && setContestToDelete(null)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("feather-admin-delete-confirm-title")}</DialogTitle>
            <DialogDescription>{t("feather-admin-delete-confirm-desc")}</DialogDescription>
          </DialogHeader>
          {contestToDelete && (
            <div className="space-y-1 rounded-md border border-border p-3 text-sm">
              <p className="font-medium break-words"><bdi>{contestToDelete.name}</bdi></p>
              <p className="flex flex-wrap gap-x-3 text-muted-foreground">
                <span>{wikiName(contestToDelete.wiki_dbname)}</span>
                <span>{t("feather-admin-article-count", contestToDelete.total_articles ?? 0)}</span>
              </p>
            </div>
          )}
          <DialogFooter>
            <Button
              variant="outline"
              disabled={!!contestToDelete && busy.has(contestToDelete.code)}
              onClick={() => setContestToDelete(null)}
            >
              {t("feather-submit-cancel")}
            </Button>
            <Button
              variant="destructive"
              disabled={!contestToDelete || busy.has(contestToDelete.code)}
              onClick={async () => {
                if (!contestToDelete) return;
                const code = contestToDelete.code;
                if (await run(code, () => deleteContest(code), "feather-admin-delete-success", "feather-contest-settings-delete-failed")) {
                  setContestToDelete(null);
                }
              }}
            >
              {contestToDelete && busy.has(contestToDelete.code) ? (
                <Loader2 className="animate-spin" aria-hidden="true" />
              ) : (
                <Trash2 aria-hidden="true" />
              )}
              {t("feather-admin-delete-confirm-btn")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={!!contestToReject}
        onOpenChange={(open) => {
          if (!open) {
            setContestToReject(null);
            setRejectionReason("");
          }
        }}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("feather-admin-reject-dialog-title")}</DialogTitle>
            <DialogDescription>{t("feather-admin-reject-dialog-desc")}</DialogDescription>
          </DialogHeader>
          {contestToReject && (
            <div className="space-y-3">
              <p className="text-sm font-medium break-words"><bdi>{contestToReject.name}</bdi></p>
              <div className="space-y-1.5">
                <label htmlFor="admin-reject-reason" className="text-sm font-medium">
                  {t("feather-admin-reject-reason-label")} <span aria-hidden="true">*</span>
                </label>
                <Textarea
                  id="admin-reject-reason"
                  required
                  value={rejectionReason}
                  onChange={(e) => setRejectionReason(e.target.value)}
                  placeholder={t("feather-admin-reject-reason-placeholder")}
                  rows={3}
                  aria-describedby="admin-reject-reason-hint"
                />
                <p id="admin-reject-reason-hint" className="text-xs text-muted-foreground">
                  {t("feather-admin-reject-reason-hint")}
                </p>
              </div>
            </div>
          )}
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setContestToReject(null);
                setRejectionReason("");
              }}
            >
              {t("feather-submit-cancel")}
            </Button>
            <Button
              variant="destructive"
              disabled={!contestToReject || !rejectionReason.trim() || busy.has(contestToReject.code)}
              onClick={async () => {
                if (!contestToReject) return;
                const code = contestToReject.code;
                const reason = rejectionReason.trim();
                if (await run(code, () => rejectContest(code, reason), "feather-admin-rejected-success", "feather-admin-reject-failed")) {
                  setContestToReject(null);
                  setRejectionReason("");
                }
              }}
            >
              {contestToReject && busy.has(contestToReject.code) && <Loader2 className="animate-spin" aria-hidden="true" />}
              {t("feather-admin-reject-confirm-btn")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
