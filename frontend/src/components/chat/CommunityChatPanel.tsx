"use client";

import React, { useState, useRef, useEffect, useMemo } from "react";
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
  editChatMessage,
  CHAT_EDIT_WINDOW_MS,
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
  Reply,
  Pencil,
  X,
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

// @mentions, as the backend reads them (chatMentionRe): usernames with spaces
// are written with underscores, trailing punctuation is not part of the name.
const MENTION_RE = /(^|[^\p{L}\p{N}_])@([^\s@]+)/gu;
const MENTION_TRAIL = /[.,:;!?)\]}'"…।]+$/;
const mentionName = (raw: string) => raw.replace(MENTION_TRAIL, "").replace(/_/g, " ").trim();
const sameUser = (a: string, b: string) => a.replace(/_/g, " ").toLowerCase() === b.replace(/_/g, " ").toLowerCase();

/** Message text with @mentions as links to the user's profile (highlighted when it is you). */
function renderChatText(text: string, me?: string | null): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  let last = 0;
  for (const m of text.matchAll(MENTION_RE)) {
    const raw = m[2];
    const name = mentionName(raw);
    if (!name) continue;
    const start = m.index! + m[1].length;
    const tokenLen = 1 + raw.replace(MENTION_TRAIL, "").length;
    out.push(text.slice(last, start));
    out.push(
      <Link
        key={start}
        href={`/users/${encodeURIComponent(name)}`}
        className={`font-semibold hover:underline ${me && sameUser(name, me) ? "rounded-sm bg-primary/15 px-0.5 text-primary" : "text-primary"}`}
      >
        <bdi>@{name}</bdi>
      </Link>
    );
    last = start + tokenLen;
  }
  out.push(text.slice(last));
  return out;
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
  const [replyTo, setReplyTo] = useState<CommunityChatMessage | null>(null);
  const [editing, setEditing] = useState<{ id: number; text: string } | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  // @mention autocomplete: the partial name typed after "@" before the caret.
  const [mentionQuery, setMentionQuery] = useState<string | null>(null);
  const [mentionIndex, setMentionIndex] = useState(0);
  // Re-render once a minute so the Edit button disappears when the window closes.
  const [, setNowTick] = useState(0);
  useEffect(() => {
    const id = setInterval(() => setNowTick((v) => v + 1), 60_000);
    return () => clearInterval(id);
  }, []);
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
    queryKey: ["my-chat-status", contestCode, isCampaignChat ? "campaign" : "local"],
    queryFn: () => fetchMyChatStatus(contestCode, isCampaignChat),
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

  // People who can be @mentioned: whoever wrote here, plus the juries and organizers.
  const mentionCandidates = useMemo(() => {
    const names = new Map<string, string>();
    const add = (n?: string | null) => {
      if (n && !(currentUsername && sameUser(n, currentUsername))) names.set(n.toLowerCase(), n);
    };
    messages.forEach((m) => add(m.username));
    contestRoles?.juries?.forEach(add);
    contestRoles?.organizers?.forEach(add);
    return [...names.values()];
  }, [messages, contestRoles, currentUsername]);
  const mentionMatches =
    mentionQuery === null
      ? []
      : mentionCandidates
          .filter((n) => n.toLowerCase().startsWith(mentionQuery.replace(/_/g, " ").toLowerCase()))
          .slice(0, 6);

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
        ? postCampaignChatMessage(contestCode, msg, replyTo?.id)
        : postChatMessage(contestCode, msg, undefined, replyTo?.id),
    onSuccess: () => {
      setMessageText("");
      setReplyTo(null);
      setMentionQuery(null);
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

  // Mutation: Edit own message (within CHAT_EDIT_WINDOW_MS)
  const editMutation = useMutation({
    mutationFn: ({ id, text }: { id: number; text: string }) => editChatMessage(contestCode, id, text),
    onSuccess: () => {
      setEditing(null);
      toast.success(t("feather-chat-edited-toast"));
      queryClient.invalidateQueries({ queryKey: ["chat-messages", contestCode] });
    },
    onError: (err: any) => {
      toast.error(err.message || t("feather-chat-error-edit"));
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

  // Tracks "@partial" right before the caret for the mention suggestions.
  const updateMentionQuery = (value: string, caret: number | null) => {
    const m = value.slice(0, caret ?? value.length).match(/(?:^|[^\p{L}\p{N}_])@([^\s@]*)$/u);
    setMentionQuery(m ? m[1] : null);
    setMentionIndex(0);
  };

  const insertMention = (name: string) => {
    const el = inputRef.current;
    const caret = el?.selectionStart ?? messageText.length;
    const before = messageText.slice(0, caret).replace(/@([^\s@]*)$/u, `@${name.replace(/ /g, "_")} `);
    const next = before + messageText.slice(caret);
    setMessageText(next);
    setMentionQuery(null);
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(before.length, before.length);
    });
  };

  const handleComposerKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (mentionMatches.length > 0) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        const d = e.key === "ArrowDown" ? 1 : -1;
        setMentionIndex((i) => (i + d + mentionMatches.length) % mentionMatches.length);
        return;
      }
      if (e.key === "Enter" || e.key === "Tab") {
        e.preventDefault();
        insertMention(mentionMatches[mentionIndex] ?? mentionMatches[0]);
        return;
      }
    }
    if (e.key === "Escape") {
      if (mentionQuery !== null) setMentionQuery(null);
      else if (replyTo) setReplyTo(null);
    }
  };

  const startReply = (msg: CommunityChatMessage) => {
    setEditing(null);
    setReplyTo(msg);
    requestAnimationFrame(() => inputRef.current?.focus());
  };

  const scrollToMessage = (id: number) => {
    const el = document.getElementById(`chat-msg-${id}`);
    if (!el) return;
    el.scrollIntoView({ block: "center", behavior: "smooth" });
    el.classList.add("bg-primary/10");
    setTimeout(() => el.classList.remove("bg-primary/10"), 1500);
  };

  const openModerationModal = (username: string, defaultAction: "warn" | "timeout" | "ban" = "warn") => {
    setModTargetUser(username);
    setModAction(defaultAction);
    setModReason("");
    setIsModDialogOpen(true);
  };

  const isUserMuted = myStatus?.status === "timed_out";
  const isUserBanned = myStatus?.status === "banned";
  const isNotParticipant = myStatus?.status === "not_participant";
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
              const isMine = !!currentUsername && sameUser(msg.username, currentUsername);
              const canEdit = isMine && !msg.is_deleted && !cannotPost && Date.now() - chatMillis(msg.created_at) < CHAT_EDIT_WINDOW_MS;
              const isEditing = editing?.id === msg.id;
              const actionBtn =
                "sm:opacity-0 sm:group-hover:opacity-100 focus-visible:opacity-100 transition-opacity p-1.5 sm:p-1 rounded-sm hover:bg-muted text-muted-foreground hover:text-foreground cursor-pointer";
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
              const actions = (
                <span className="flex shrink-0 items-center">
                  {!msg.is_deleted && !cannotPost && (
                    <button
                      type="button"
                      onClick={() => startReply(msg)}
                      className={actionBtn}
                      title={t("feather-chat-reply")}
                      aria-label={t("feather-chat-reply")}
                    >
                      <Reply className="h-4 w-4 sm:h-3 sm:w-3" />
                    </button>
                  )}
                  {canEdit && !isEditing && (
                    <button
                      type="button"
                      onClick={() => {
                        setReplyTo(null);
                        setEditing({ id: msg.id, text: msg.message });
                      }}
                      className={actionBtn}
                      title={t("feather-chat-edit-hint", 15)}
                      aria-label={t("feather-chat-edit")}
                    >
                      <Pencil className="h-4 w-4 sm:h-3 sm:w-3" />
                    </button>
                  )}
                  {modMenu}
                </span>
              );

              return (
                <div
                  key={msg.id}
                  id={`chat-msg-${msg.id}`}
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
                        {actions}
                      </div>
                    )}

                    {/* The message this one answers */}
                    {msg.reply_to_id && (
                      <button
                        type="button"
                        onClick={() => scrollToMessage(msg.reply_to_id!)}
                        className="mt-1 flex w-full min-w-0 items-center gap-1.5 rounded-sm border-s-2 border-primary/50 bg-muted/40 px-2 py-0.5 text-start text-muted-foreground hover:bg-muted/70 cursor-pointer"
                      >
                        <Reply className="h-3 w-3 shrink-0" />
                        <span className="shrink-0 font-semibold text-foreground/80">
                          <bdi>{msg.reply_to_username}</bdi>
                        </span>
                        <span className="min-w-0 truncate">
                          {msg.reply_to_deleted ? <i>{t("feather-chat-reply-deleted")}</i> : msg.reply_to_message}
                        </span>
                      </button>
                    )}

                    {/* Content */}
                    <div className="flex items-start gap-1.5">
                      {msg.is_deleted ? (
                        <p className={`${grouped ? "" : "mt-1 "}flex-1 text-muted-foreground italic flex items-center gap-1.5 text-xs`}>
                          <ShieldAlert className="h-3 w-3 text-muted-foreground shrink-0" />
                          <span>{t("feather-chat-deleted-msg", msg.deleted_reason || t("feather-chat-deleted-default-reason"))}</span>
                        </p>
                      ) : isEditing ? (
                        <form
                          className={`${grouped ? "" : "mt-1 "}flex flex-1 min-w-0 flex-wrap items-center gap-1.5`}
                          onSubmit={(e) => {
                            e.preventDefault();
                            const text = editing.text.trim();
                            if (!text || editMutation.isPending) return;
                            if (text === msg.message) return setEditing(null);
                            editMutation.mutate({ id: msg.id, text });
                          }}
                        >
                          <input
                            autoFocus
                            value={editing.text}
                            maxLength={1000}
                            onChange={(e) => setEditing({ id: msg.id, text: e.target.value })}
                            onKeyDown={(e) => e.key === "Escape" && setEditing(null)}
                            aria-label={t("feather-chat-edit")}
                            className="h-8 flex-1 min-w-40 rounded-md border border-border bg-background inset-shadow-well px-2 text-base sm:text-xs text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                          />
                          <Button type="submit" size="sm" className="h-8 text-xs" disabled={!editing.text.trim() || editMutation.isPending}>
                            {t("feather-chat-edit-save")}
                          </Button>
                          <Button type="button" size="sm" variant="ghost" className="h-8 text-xs" onClick={() => setEditing(null)}>
                            {t("feather-chat-edit-cancel")}
                          </Button>
                        </form>
                      ) : (
                        <p className={`${grouped ? "" : "mt-1 "}flex-1 min-w-0 text-foreground text-xs leading-relaxed break-words [overflow-wrap:anywhere] whitespace-pre-wrap`}>
                          {renderChatText(msg.message, currentUsername)}
                          {msg.edited_at && (
                            <span className="ms-1 text-[10px] text-muted-foreground" title={formatDate(msg.edited_at)}>
                              {t("feather-chat-edited")}
                            </span>
                          )}
                        </p>
                      )}
                      {grouped && actions}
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
              {replyTo && (
                <div className="flex items-center gap-2 rounded-md border-s-2 border-primary/60 bg-muted/40 px-2 py-1 text-xs">
                  <Reply className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                  <span className="min-w-0 flex-1 truncate text-muted-foreground">
                    <span className="font-semibold text-foreground">
                      {t("feather-chat-replying-to", `\u2068${replyTo.username}\u2069`)}
                    </span>{" "}
                    {replyTo.message}
                  </span>
                  <button
                    type="button"
                    onClick={() => setReplyTo(null)}
                    className="rounded-sm p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer"
                    title={t("feather-chat-reply-cancel")}
                    aria-label={t("feather-chat-reply-cancel")}
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              )}
              <div className="relative flex items-center gap-2">
                {mentionMatches.length > 0 && (
                  <ul
                    role="listbox"
                    aria-label={t("feather-chat-mention-suggestions")}
                    className="absolute bottom-full start-0 z-20 mb-1 w-64 max-w-full overflow-hidden rounded-lg border border-border bg-popover py-1 text-xs text-popover-foreground shadow-lg"
                  >
                    {mentionMatches.map((name, idx) => (
                      <li key={name} role="option" aria-selected={idx === mentionIndex}>
                        <button
                          type="button"
                          onMouseDown={(e) => e.preventDefault()}
                          onClick={() => insertMention(name)}
                          className={`flex w-full items-center gap-2 px-2.5 py-1.5 text-start cursor-pointer ${
                            idx === mentionIndex ? "bg-muted text-foreground" : "hover:bg-muted/60"
                          }`}
                        >
                          <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full border border-border bg-muted text-[10px] font-bold">
                            {name.slice(0, 1).toUpperCase()}
                          </span>
                          <bdi className="truncate">{name}</bdi>
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
                <input
                  ref={inputRef}
                  type="text"
                  value={messageText}
                  onChange={(e) => {
                    setMessageText(e.target.value);
                    updateMentionQuery(e.target.value, e.target.selectionStart);
                  }}
                  onKeyDown={handleComposerKeyDown}
                  onBlur={() => setMentionQuery(null)}
                  disabled={cannotPost || postMutation.isPending}
                  placeholder={
                    cannotPost
                      ? isUserBanned
                        ? t("feather-chat-banned-banner")
                        : isNotParticipant
                          ? t("feather-chat-not-participant")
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
                  <span>{isNotParticipant ? t("feather-chat-not-participant") : t("feather-chat-rules-hint")}</span>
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
