"use client";

import React, { useState, useRef, useEffect } from "react";
import { loginHref, requestedLang } from "@/lib/langParam";
import Link from "next/link";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  fetchChatMessages,
  postChatMessage,
  fetchCampaignChatMessages,
  postCampaignChatMessage,
  deleteChatMessage,
  moderateChatUser,
  fetchChatModerationLog,
  fetchMyChatStatus,
  CommunityChatMessage,
  UserChatModeration,
} from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import {
  MessageSquare,
  Send,
  Shield,
  ShieldAlert,
  AlertTriangle,
  Trash2,
  Clock,
  Ban,
  CheckCircle2,
  MoreVertical,
  RefreshCw,
  Info,
  Layers,
  MessageCircle,
} from "lucide-react";
import { WikimediaLogoIcon } from "@/components/icons/CodexIcons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardContent } from "@/components/ui/card";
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
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";
import type { ContestRoleScope } from "@/components/users/UserBadge";
import { toast } from "sonner";

interface CommunityChatPanelProps {
  contestCode: string;
  contestName: string;
  isUmbrella?: boolean;
  parentContestId?: number | null;
  isJuryOrAdmin?: boolean;
  currentUsername?: string;
  contestRoles?: ContestRoleScope;
}

/** Milliseconds of a chat timestamp; the server's zone-less "YYYY-MM-DD HH:MM:SS" is UTC. */
function chatMillis(ts: string): number {
  return Date.parse(/[zZ]|[+-]\d\d:?\d\d$/.test(ts) ? ts : ts.replace(" ", "T") + "Z");
}

export default function CommunityChatPanel({
  contestCode,
  contestName,
  isUmbrella,
  parentContestId,
  isJuryOrAdmin,
  currentUsername,
  contestRoles,
}: CommunityChatPanelProps) {
  const { t, formatDate, n, locale } = useI18n();
  const queryClient = useQueryClient();
  const listRef = useRef<HTMLDivElement>(null);

  // Active channel: "local" (contest chat) vs "campaign" (umbrella lounge)
  const [activeChannel, setActiveChannel] = useState<"local" | "campaign">("local");
  const isCampaignChat = activeChannel === "campaign";

  const [messageText, setMessageText] = useState("");
  const [reqLang, setReqLang] = useState(""); // ?userlang= kept on the login link
  useEffect(() => setReqLang(requestedLang()), [locale]);
  const [autoModError, setAutoModError] = useState<{
    reason: string;
    action: string;
  } | null>(null);

  // Moderation Dialog State
  const [modTargetUser, setModTargetUser] = useState<string | null>(null);
  const [modAction, setModAction] = useState<"warn" | "timeout" | "ban" | "unban">("warn");
  const [modTimeoutDurationMinutes, setModTimeoutDurationMinutes] = useState<number>(60); // 60 mins default
  const [modReason, setModReason] = useState("");
  const [isModDialogOpen, setIsModDialogOpen] = useState(false);

  // Moderation Audit Log Dialog
  const [isLogDialogOpen, setIsLogDialogOpen] = useState(false);

  // Query: My Chat Status (muted, banned, warnings)
  const { data: myStatus, refetch: refetchStatus } = useQuery({
    queryKey: ["my-chat-status", contestCode],
    queryFn: () => fetchMyChatStatus(contestCode),
    enabled: Boolean(currentUsername),
    refetchInterval: 10000,
  });

  // Query: Chat Messages with 5s polling
  const {
    data: messagesData,
    isLoading: isLoadingMessages,
    isFetching: isFetchingMessages,
    refetch: refetchMessages,
  } = useQuery({
    queryKey: ["chat-messages", contestCode, isCampaignChat ? "campaign" : "local"],
    queryFn: () =>
      isCampaignChat
        ? fetchCampaignChatMessages(contestCode, undefined, 100)
        : fetchChatMessages(contestCode, undefined, undefined, 100),
    refetchInterval: 5000,
  });

  // Query: Moderation Audit Log (Jury/Admin only)
  const { data: modLogs } = useQuery({
    queryKey: ["chat-mod-logs", contestCode],
    queryFn: () => fetchChatModerationLog(contestCode),
    enabled: Boolean(isJuryOrAdmin && isLogDialogOpen),
  });

  const messages: CommunityChatMessage[] = messagesData?.items || [];

  // Keep the newest message in view by scrolling the list itself. scrollIntoView would also
  // scroll the page, pulling the contest header and tabs out of sight.
  useEffect(() => {
    const el = listRef.current;
    if (el && messages.length > 0) el.scrollTop = el.scrollHeight;
  }, [messages.length]);

  // Mutation: Post Message
  const postMutation = useMutation({
    mutationFn: (msg: string) =>
      isCampaignChat
        ? postCampaignChatMessage(contestCode, msg)
        : postChatMessage(contestCode, msg),
    onSuccess: () => {
      setMessageText("");
      setAutoModError(null);
      queryClient.invalidateQueries({ queryKey: ["chat-messages", contestCode] });
      queryClient.invalidateQueries({ queryKey: ["my-chat-status", contestCode] });
    },
    onError: (err: any) => {
      const msg = err.message || t("feather-chat-error-post");
      if (
        msg.toLowerCase().includes("harmful") ||
        msg.toLowerCase().includes("moderation") ||
        msg.toLowerCase().includes("strike")
      ) {
        setAutoModError({ reason: msg, action: "blocked" });
      }
      toast.error(msg);
      refetchStatus();
    },
  });

  // Mutation: Delete Message
  const deleteMutation = useMutation({
    mutationFn: ({ messageId, reason }: { messageId: number; reason?: string }) =>
      deleteChatMessage(contestCode, messageId, reason),
    onSuccess: () => {
      toast.success(t("feather-chat-msg-removed"));
      queryClient.invalidateQueries({ queryKey: ["chat-messages", contestCode] });
    },
    onError: (err: any) => {
      toast.error(err.message || t("feather-chat-error-remove"));
    },
  });

  // Mutation: Moderate User
  const moderateMutation = useMutation({
    mutationFn: () =>
      moderateChatUser(
        contestCode,
        modTargetUser!,
        modAction,
        modAction === "timeout" ? modTimeoutDurationMinutes : undefined,
        modReason || undefined
      ),
    onSuccess: () => {
      toast.success(t("feather-chat-mod-action-applied", modTargetUser || ""));
      setIsModDialogOpen(false);
      setModReason("");
      queryClient.invalidateQueries({ queryKey: ["chat-messages", contestCode] });
      queryClient.invalidateQueries({ queryKey: ["chat-mod-logs", contestCode] });
    },
    onError: (err: any) => {
      toast.error(err.message || t("feather-chat-error-moderate"));
    },
  });

  const handleSendMessage = (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = messageText.trim();
    if (!trimmed || postMutation.isPending) return;
    postMutation.mutate(trimmed);
  };

  const openModerationModal = (username: string, defaultAction: "warn" | "timeout" | "ban" = "warn") => {
    setModTargetUser(username);
    setModAction(defaultAction);
    setModReason("");
    setIsModDialogOpen(true);
  };

  const isUserMuted = myStatus?.status === "timed_out";
  const isUserBanned = myStatus?.status === "banned";
  const cannotPost = !currentUsername || isUserMuted || isUserBanned || (myStatus && !myStatus.can_chat);

  return (
    <Card className="border border-border/70 shadow-sm bg-card overflow-hidden">
      {/* Header with Channel Switcher and Security Actions */}
      <CardHeader className="p-3.5 sm:p-4 border-b border-border/60 bg-muted/20">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          {/* Channel switcher: only when there is a second (campaign) channel to switch to */}
          {(isUmbrella || parentContestId) ? (
          <div className="flex items-center gap-1.5 p-1 rounded-lg bg-muted/60 border border-border/40 w-fit">
            <button
              type="button"
              onClick={() => setActiveChannel("local")}
              className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium transition-all cursor-pointer ${
                activeChannel === "local"
                  ? "bg-background text-foreground shadow-xs font-semibold"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <MessageCircle className="h-3.5 w-3.5 text-primary" />
              <span>{t("feather-chat-tab-local")}</span>
            </button>

            {(isUmbrella || parentContestId) && (
              <button
                type="button"
                onClick={() => setActiveChannel("campaign")}
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium transition-all cursor-pointer ${
                  activeChannel === "campaign"
                    ? "bg-background text-foreground shadow-xs font-semibold"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Layers className="h-3.5 w-3.5 text-warning" />
                <span>{t("feather-chat-tab-campaign")}</span>
              </button>
            )}
          </div>
          ) : <span aria-hidden="true" />}

          {/* Right Status Actions & Admin Tools */}
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => refetchMessages()}
              disabled={isFetchingMessages}
              className="h-10 sm:h-7 px-2 text-xs gap-1 cursor-pointer"
              title={t("feather-chat-refresh-title")}
            >
              <RefreshCw className={`h-3 w-3 ${isFetchingMessages ? "animate-spin" : ""}`} />
            </Button>


            {isJuryOrAdmin && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => setIsLogDialogOpen(true)}
                className="h-10 sm:h-7 px-2.5 text-xs gap-1.5 font-medium cursor-pointer border-primary/30 text-primary hover:bg-primary/5"
              >
                <Shield className="h-3.5 w-3.5" />
                <span>{t("feather-chat-mod-drawer-title")}</span>
              </Button>
            )}
          </div>
        </div>
      </CardHeader>

      <CardContent className="p-0">
        {/* Warning / Ban Banners */}
        {isUserBanned && (
          <div className="p-3 bg-destructive/10 border-b border-destructive/30 flex items-center gap-2.5 text-xs text-destructive">
            <Ban className="h-4 w-4 shrink-0" />
            <span className="font-semibold">{t("feather-chat-banned-banner")}</span>
          </div>
        )}

        {isUserMuted && !isUserBanned && (
          <div className="p-3 bg-warning/10 border-b border-warning/30 flex items-center gap-2.5 text-xs text-warning dark:text-warning">
            <Clock className="h-4 w-4 shrink-0 text-warning" />
            <span className="font-medium">
              {t(
                "feather-chat-timed-out-banner",
                myStatus?.timeout_until ? formatDate(myStatus.timeout_until) : ""
              )}
            </span>
          </div>
        )}

        {/* Auto-Mod Warning Banner */}
        {autoModError && (
          <div className="p-3 bg-destructive/10 border-b border-destructive/30 flex items-center justify-between gap-2.5 text-xs text-destructive">
            <div className="flex items-center gap-2">
              <ShieldAlert className="h-4 w-4 shrink-0" />
              <span>
                <strong>{t("feather-chat-mod-automod-alert")}</strong>: {autoModError.reason}
              </span>
            </div>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setAutoModError(null)}
              className="h-6 px-2 text-xs"
            >
              {t("feather-chat-mod-dismiss")}
            </Button>
          </div>
        )}

        {/* Messages Stream Container */}
        <div ref={listRef} className="h-[min(60dvh,520px)] min-h-[260px] overflow-y-auto overflow-x-hidden p-3 sm:p-4 bg-muted/5">
          {isLoadingMessages ? (
            <div className="h-full flex items-center justify-center text-xs text-muted-foreground gap-2">
              <RefreshCw className="h-4 w-4 animate-spin text-primary" />
              <span>{t("feather-chat-loading")}</span>
            </div>
          ) : messages.length === 0 ? (
            <div className="h-full flex flex-col items-center justify-center text-center p-6 text-muted-foreground">
              <div className="h-10 w-10 rounded-full bg-muted/60 flex items-center justify-center mb-2.5">
                <MessageSquare className="h-5 w-5 text-muted-foreground" />
              </div>
              <p className="text-xs font-medium text-foreground max-w-sm">
                {t("feather-chat-empty")}
              </p>
            </div>
          ) : (
            messages.map((msg, i) => {
              const isSysopOrJury = msg.user_role === "jury" || msg.user_role === "admin" || msg.user_role === "owner";
              // Like a messaging app: a message right after the same person's
              // (within 5 minutes) joins their group, without avatar or name.
              const prev = messages[i - 1];
              const grouped =
                !!prev &&
                prev.username === msg.username &&
                prev.is_campaign_chat === msg.is_campaign_chat &&
                chatMillis(msg.created_at) - chatMillis(prev.created_at) < 5 * 60_000;
              const modMenu = isJuryOrAdmin && (
                        <DropdownMenu>
                          <DropdownMenuTrigger
                            className="sm:opacity-0 sm:group-hover:opacity-100 focus-visible:opacity-100 data-[popup-open]:opacity-100 transition-opacity p-1.5 sm:p-1 rounded-sm hover:bg-muted text-muted-foreground hover:text-foreground cursor-pointer"
                            title={t("feather-chat-mod-menu")}
                          >
                            <MoreVertical className="h-4 w-4 sm:h-3 sm:w-3" />
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end" className="w-44 text-xs">
                            {!msg.is_deleted && (
                              <DropdownMenuItem
                                onClick={() => deleteMutation.mutate({ messageId: msg.id })}
                                className="text-destructive gap-1.5 cursor-pointer"
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                                <span>{t("feather-chat-mod-action-delete")}</span>
                              </DropdownMenuItem>
                            )}
                            <DropdownMenuSeparator />
                            <DropdownMenuItem
                              onClick={() => openModerationModal(msg.username, "warn")}
                              className="gap-1.5 cursor-pointer text-warning dark:text-warning"
                            >
                              <AlertTriangle className="h-3.5 w-3.5" />
                              <span>{t("feather-chat-mod-action-warn")}</span>
                            </DropdownMenuItem>
                            <DropdownMenuItem
                              onClick={() => openModerationModal(msg.username, "timeout")}
                              className="gap-1.5 cursor-pointer text-warning dark:text-warning"
                            >
                              <Clock className="h-3.5 w-3.5" />
                              <span>{t("feather-chat-mod-action-timeout")}</span>
                            </DropdownMenuItem>
                            <DropdownMenuItem
                              onClick={() => openModerationModal(msg.username, "ban")}
                              className="gap-1.5 cursor-pointer text-destructive"
                            >
                              <Ban className="h-3.5 w-3.5" />
                              <span>{t("feather-chat-mod-action-ban")}</span>
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      );

              return (
                <div
                  key={msg.id}
                  className={`group flex items-start gap-2.5 text-xs transition-colors rounded-lg px-2 ${grouped ? "py-0.5" : "pt-2 pb-0.5 [&:not(:first-child)]:mt-3"} ${
                    msg.is_deleted ? "bg-muted/40 border border-border/40 opacity-75" : "hover:bg-muted/30"
                  }`}
                >
                  {/* Avatar on the first message of a group; later ones show the time on hover in its place */}
                  <div className="shrink-0 w-7">
                    {grouped ? (
                      <span className="block pt-0.5 text-center text-[10px] leading-4 tabular-nums text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity">
                        {formatDate(msg.created_at, { hour: "2-digit", minute: "2-digit" })}
                      </span>
                    ) : (
                      <div
                        className={`mt-0.5 h-7 w-7 rounded-full flex items-center justify-center font-bold text-xs border ${
                          isSysopOrJury
                            ? "bg-primary/10 text-primary border-primary/25"
                            : "bg-muted text-foreground/80 border-border"
                        }`}
                      >
                        {msg.username.slice(0, 1).toUpperCase()}
                      </div>
                    )}
                  </div>

                  {/* Message Bubble Body */}
                  <div className="flex-1 min-w-0">
                    {!grouped && (
                      <div className="flex items-center gap-1.5 flex-wrap">
                        <Link
                          href={`/users/${encodeURIComponent(msg.username)}`}
                          className="font-semibold text-foreground hover:underline"
                        >
                          <bdi>{msg.username}</bdi>
                        </Link>

                        {msg.is_campaign_chat && (
                          <Badge variant="outline" className="text-xs px-1 py-0 border-warning/30 text-warning">
                            {t("feather-chat-badge-campaign")}
                          </Badge>
                        )}

                        <span className="text-xs text-muted-foreground ms-auto">
                          {formatDate(msg.created_at)}
                        </span>
                        {modMenu}
                      </div>
                    )}

                    {/* Content */}
                    <div className="flex items-start gap-1.5">
                      {msg.is_deleted ? (
                        <p className={`${grouped ? "" : "mt-1 "}flex-1 text-muted-foreground italic flex items-center gap-1.5 text-xs`}>
                          <ShieldAlert className="h-3 w-3 text-muted-foreground shrink-0" />
                          <span>{t("feather-chat-deleted-msg", msg.deleted_reason || t("feather-chat-deleted-default-reason"))}</span>
                        </p>
                      ) : (
                        <p className={`${grouped ? "" : "mt-1 "}flex-1 min-w-0 text-foreground text-xs leading-relaxed break-words [overflow-wrap:anywhere] whitespace-pre-wrap`}>
                          {msg.message}
                        </p>
                      )}
                      {grouped && modMenu}
                    </div>
                  </div>
                </div>
              );
            })
          )}
        </div>

        {/* Input Composer Section */}
        <div className="p-3 border-t border-border/70 bg-card">
          {!currentUsername ? (
            <div className="p-2.5 rounded-lg border border-border/60 bg-muted/30 text-center flex items-center justify-between gap-3 text-xs">
              <span className="text-muted-foreground">{t("feather-chat-login-required")}</span>
              <a
                href={loginHref(`/contests/${contestCode}`, { userlang: reqLang })}
                className="inline-flex items-center gap-1.5 px-3 py-1 rounded-md bg-primary text-primary-foreground font-semibold hover:opacity-90 transition-opacity text-xs cursor-pointer shadow-xs"
              >
                <WikimediaLogoIcon className="h-3.5 w-3.5" />
                <span>{t("feather-nav-login-short")}</span>
              </a>
            </div>
          ) : (
            <form onSubmit={handleSendMessage} className="space-y-2">
              <div className="flex items-center gap-2">
                <input
                  type="text"
                  value={messageText}
                  onChange={(e) => setMessageText(e.target.value)}
                  disabled={cannotPost || postMutation.isPending}
                  placeholder={
                    cannotPost
                      ? isUserBanned
                        ? t("feather-chat-banned-banner")
                        : t("feather-chat-muted-placeholder")
                      : t("feather-chat-input-placeholder")
                  }
                  className="flex-1 min-w-0 h-9 px-3 rounded-lg border border-border bg-background text-base sm:text-xs text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:opacity-50"
                  maxLength={1000}
                />
                <Button
                  type="submit"
                  size="sm"
                  disabled={cannotPost || !messageText.trim() || postMutation.isPending}
                  className="h-9 px-3.5 gap-1.5 text-xs font-semibold cursor-pointer shrink-0"
                >
                  <Send className="h-3.5 w-3.5" />
                  <span className="hidden sm:inline">{t("feather-chat-send-btn")}</span>
                </Button>
              </div>

              {/* Guidelines Hint */}
              <div className="flex items-center justify-between text-xs text-muted-foreground px-1">
                <span className="flex min-w-0 items-start gap-1">
                  <Info className="mt-0.5 h-3 w-3 shrink-0" />
                  <span>{t("feather-chat-rules-hint")}</span>
                </span>
                <span className="shrink-0 ms-2 tabular-nums">{n(messageText.length)}/{n(1000)}</span>
              </div>
            </form>
          )}
        </div>
      </CardContent>

      {/* Manual Moderation Modal for Juries/Admins */}
      <Dialog open={isModDialogOpen} onOpenChange={setIsModDialogOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-base">
              <Shield className="h-4 w-4 text-primary" />
              <span>{t("feather-chat-mod-user-title", modTargetUser || "")}</span>
            </DialogTitle>
            <DialogDescription className="text-xs">
              {t("feather-chat-mod-user-desc")}
            </DialogDescription>
          </DialogHeader>

          <div className="space-y-3.5 py-2 text-xs">
            {/* Action Selector */}
            <div className="space-y-1.5">
              <label className="font-semibold text-foreground">{t("feather-chat-mod-action-type")}</label>
              <div className="grid grid-cols-4 gap-1.5">
                {(["warn", "timeout", "ban", "unban"] as const).map((act) => (
                  <button
                    key={act}
                    type="button"
                    onClick={() => setModAction(act)}
                    className={`py-1.5 px-2 rounded-md border text-center font-medium capitalize transition-all cursor-pointer ${
                      modAction === act
                        ? "border-primary bg-primary/10 text-primary font-bold"
                        : "border-border bg-card hover:bg-muted/50 text-muted-foreground"
                    }`}
                  >
                    {t(`feather-chat-mod-act-${act}`)}
                  </button>
                ))}
              </div>
            </div>

            {/* Timeout Duration Selector if Timeout */}
            {modAction === "timeout" && (
              <div className="space-y-1.5">
                <label className="font-semibold text-foreground">{t("feather-chat-mod-timeout-label")}</label>
                <div className="grid grid-cols-4 gap-1.5">
                  {[
                    { label: t("feather-chat-mod-timeout-15m"), min: 15 },
                    { label: t("feather-chat-mod-timeout-1h"), min: 60 },
                    { label: t("feather-chat-mod-timeout-24h"), min: 1440 },
                    { label: t("feather-chat-mod-timeout-7d"), min: 10080 },
                  ].map((dur) => (
                    <button
                      key={dur.min}
                      type="button"
                      onClick={() => setModTimeoutDurationMinutes(dur.min)}
                      className={`py-1.5 px-2 rounded-md border text-center font-medium transition-all cursor-pointer ${
                        modTimeoutDurationMinutes === dur.min
                          ? "border-primary bg-primary/10 text-primary font-bold"
                          : "border-border bg-card hover:bg-muted/50 text-muted-foreground"
                      }`}
                    >
                      {dur.label}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Reason Input */}
            <div className="space-y-1.5">
              <label className="font-semibold text-foreground">{t("feather-chat-mod-reason-label")}</label>
              <input
                type="text"
                value={modReason}
                onChange={(e) => setModReason(e.target.value)}
                placeholder={t("feather-chat-mod-reason-placeholder")}
                className="w-full h-8 px-2.5 rounded-md border border-border bg-background text-xs"
              />
            </div>
          </div>

          <DialogFooter>
            <Button
              variant="outline"
              size="sm"
              onClick={() => setIsModDialogOpen(false)}
              className="text-xs cursor-pointer"
            >
              {t("feather-submit-cancel")}
            </Button>
            <Button
              size="sm"
              onClick={() => moderateMutation.mutate()}
              disabled={moderateMutation.isPending}
              variant={modAction === "ban" || modAction === "timeout" ? "destructive" : "default"}
              className="text-xs font-semibold cursor-pointer"
            >
              {t("feather-chat-mod-confirm-btn", t(`feather-chat-mod-act-${modAction}`))}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Moderation Audit Log Viewer Dialog */}
      <Dialog open={isLogDialogOpen} onOpenChange={setIsLogDialogOpen}>
        <DialogContent className="sm:max-w-2xl max-h-[85vh] flex flex-col overflow-hidden">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-base">
              <ShieldAlert className="h-4 w-4 text-primary" />
              <span>{t("feather-chat-mod-history-title")}</span>
            </DialogTitle>
            <DialogDescription className="text-xs">
              {t("feather-chat-mod-history-desc")}
            </DialogDescription>
          </DialogHeader>

          <div className="flex-1 min-h-0 overflow-y-auto space-y-2 py-2 pe-1">
            {!modLogs || modLogs.length === 0 ? (
              <div className="text-center py-8 text-xs text-muted-foreground">
                {t("feather-chat-mod-history-empty")}
              </div>
            ) : (
              modLogs.map((log) => (
                <div
                  key={log.id}
                  className="p-2.5 rounded-lg border border-border bg-muted/20 flex items-center justify-between gap-3 text-xs"
                >
                  <div className="space-y-1 min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="font-bold text-foreground"><bdi>{log.username}</bdi></span>
                      <Badge
                        variant={
                          log.action === "ban"
                            ? "destructive"
                            : log.action === "timeout"
                            ? "secondary"
                            : "outline"
                        }
                        className="text-xs uppercase tabular-nums px-1.5 py-0"
                      >
                        {t(`feather-chat-mod-act-${log.action}`)}
                      </Badge>
                      {log.timeout_until && (
                        <span className="text-xs text-muted-foreground">
                          {t("feather-chat-until-date", formatDate(log.timeout_until))}
                        </span>
                      )}
                    </div>
                    {log.reason && (
                      <p className="text-xs text-muted-foreground truncate max-w-md">
                        {log.reason}
                      </p>
                    )}
                    <div className="text-xs text-muted-foreground">
                      {t("feather-chat-by-moderator", log.moderated_by)} • {formatDate(log.created_at)}
                    </div>
                  </div>

                  {/* Quick Unban / Lift Button */}
                  {log.action !== "unban" && (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => {
                        setModTargetUser(log.username);
                        setModAction("unban");
                        setModReason(t("feather-chat-mod-reason-lifted"));
                        moderateMutation.mutate();
                      }}
                      className="h-10 sm:h-7 px-2 text-xs gap-1 shrink-0 cursor-pointer"
                    >
                      <CheckCircle2 className="h-3 w-3 text-success" />
                      <span>{t("feather-chat-mod-lift-btn")}</span>
                    </Button>
                  )}
                </div>
              ))
            )}
          </div>
        </DialogContent>
      </Dialog>
    </Card>
  );
}
