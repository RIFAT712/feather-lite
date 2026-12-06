"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Feather, LogOut, Loader2, Plus, Menu, X } from "lucide-react";
import { WikimediaLogoIcon } from "@/components/icons/CodexIcons";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { fetchMe, fetchAdminOverview, logout } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import LanguageSwitcher from "@/components/layout/LanguageSwitcher";
import ThemeToggle from "@/components/layout/ThemeToggle";
import UserBadge from "@/components/users/UserBadge";
import NotificationBell from "@/components/notifications/NotificationBell";
import { toast } from "sonner";
import { loginHref, requestedLang } from "@/lib/langParam";
import { cn } from "cn";

export default function Navbar() {
  const pathname = usePathname() || "/";
  // Keep a ?userlang= the visitor arrived with on the login link (read after
  // mount: the server render has no URL).
  const [reqLang, setReqLang] = useState("");
  useEffect(() => setReqLang(requestedLang()), [pathname]);
  const queryClient = useQueryClient();
  const { t, n } = useI18n();
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  useEffect(() => setMobileMenuOpen(false), [pathname]);

  const { data: me, isLoading } = useQuery({
    queryKey: ["me"],
    queryFn: fetchMe,
    staleTime: 60 * 1000,
  });

  const isOwner = me?.role === "owner" || Boolean((me as any)?.is_owner);
  const isAdmin = isOwner || me?.role === "admin" || Boolean((me as any)?.is_admin);

  const { data: adminOverview } = useQuery({
    queryKey: ["adminOverview"],
    queryFn: fetchAdminOverview,
    enabled: isAdmin,
    staleTime: 30 * 1000,
  });

  if (/\/contests\/[^/]+\/review(?:\/|$)/.test(pathname) || pathname === "/login" || pathname.startsWith("/login/")) {
    return null;
  }

  const handleLogout = async () => {
    try {
      await logout();
      toast.success(t("feather-nav-logout"));
      queryClient.setQueryData(["me"], { is_authenticated: false, role: "anonymous" });
      queryClient.invalidateQueries();
    } catch {
      toast.error(t("feather-nav-logout-failed"));
    }
  };

  const pending = adminOverview?.pending_contests || 0;
  const links = [
    { href: "/", label: t("feather-nav-contests"), active: pathname === "/" || (pathname.startsWith("/contests/") && pathname !== "/contests/new") },
    ...(isAdmin ? [{ href: "/admin", label: t("feather-nav-admin"), active: pathname.startsWith("/admin"), count: pending }] : []),
  ];
  const profileHref = `/users/${encodeURIComponent(me?.wiki_username || "")}`;
  const login = loginHref(pathname, { userlang: reqLang });

  return (
    <header className="sticky top-0 z-50 w-full border-b border-border bg-background/90 backdrop-blur-sm">
      <div className="mx-auto flex h-14 w-full max-w-7xl items-center gap-4 px-4 sm:px-6 lg:px-8">
        <Link href="/" className="flex shrink-0 items-center gap-2 text-foreground hover:text-primary transition-colors">
          <Feather className="size-5 text-primary" aria-hidden="true" />
          <span className="font-heading text-lg font-semibold tracking-tight">{t("feather-title")}</span>
        </Link>

        <nav className="hidden md:flex items-stretch gap-1 self-stretch">
          {links.map((l) => (
            <Link
              key={l.href}
              href={l.href}
              aria-current={l.active ? "page" : undefined}
              className={cn(
                "relative flex items-center gap-1.5 px-3 text-sm font-medium transition-colors",
                "after:absolute after:inset-x-3 after:bottom-0 after:h-0.5 after:rounded-full",
                l.active ? "text-foreground after:bg-primary" : "text-muted-foreground hover:text-foreground"
              )}
            >
              {l.label}
              {!!l.count && <Badge variant="destructive" className="h-4 px-1.5 text-[10px]">{n(l.count)}</Badge>}
            </Link>
          ))}
        </nav>

        <div className="ms-auto hidden md:flex items-center gap-2">
          <Link href="/contests/new" className={buttonVariants({ variant: "ghost", size: "sm", className: "text-primary hover:text-primary" })}>
            <Plus aria-hidden="true" />
            {t("feather-nav-create-contest")}
          </Link>
          <LanguageSwitcher />
          <ThemeToggle />
          <div className="mx-1 h-5 w-px bg-border" aria-hidden="true" />
          {isLoading ? (
            <Loader2 className="size-4 animate-spin text-muted-foreground" aria-label={t("feather-nav-session-checking")} />
          ) : me?.is_authenticated ? (
            <>
              <NotificationBell />
              <Link
                href={profileHref}
                title={t("feather-nav-profile")}
                className="flex items-center gap-2 rounded-md px-2 py-1 text-sm font-medium hover:bg-muted transition-colors"
              >
                <span className="max-w-40 truncate">{me.wiki_username}</span>
                <UserBadge username={me.wiki_username} role={me.role} />
              </Link>
              <Button variant="ghost" size="icon-sm" onClick={handleLogout} title={t("feather-nav-logout")} aria-label={t("feather-nav-logout")} className="text-muted-foreground hover:text-destructive">
                <LogOut />
              </Button>
            </>
          ) : (
            <Link href={login} className={buttonVariants({ size: "sm" })}>
              <WikimediaLogoIcon className="size-3.5" />
              <span className="hidden xl:inline">{t("feather-nav-login")}</span>
              <span className="xl:hidden">{t("feather-nav-login-short")}</span>
            </Link>
          )}
        </div>

        <div className="ms-auto flex md:hidden items-center gap-1">
          {me?.is_authenticated && <NotificationBell />}
          <Button
            variant="ghost"
            size="icon"
            onClick={() => setMobileMenuOpen((v) => !v)}
            aria-expanded={mobileMenuOpen}
            aria-label={t("feather-nav-menu")}
          >
            {mobileMenuOpen ? <X className="size-5" /> : <Menu className="size-5" />}
          </Button>
        </div>
      </div>

      {mobileMenuOpen && (
        <div className="md:hidden border-t border-border bg-background px-4 pb-4 pt-2 animate-in fade-in slide-in-from-top-1 duration-150">
          <nav className="flex flex-col">
            {links.map((l) => (
              <Link
                key={l.href}
                href={l.href}
                aria-current={l.active ? "page" : undefined}
                className={cn(
                  "flex items-center justify-between rounded-md px-3 py-2.5 text-[0.95rem] font-medium",
                  l.active ? "bg-accent text-accent-foreground" : "hover:bg-muted"
                )}
              >
                {l.label}
                {!!l.count && <Badge variant="destructive" className="h-4 px-1.5 text-[10px]">{n(l.count)}</Badge>}
              </Link>
            ))}
            <Link href="/contests/new" className="flex items-center gap-2 rounded-md px-3 py-2.5 text-[0.95rem] font-medium text-primary hover:bg-muted">
              <Plus className="size-4" aria-hidden="true" />
              {t("feather-nav-create-contest")}
            </Link>
          </nav>

          <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-border pt-3">
            <LanguageSwitcher />
            <ThemeToggle />
          </div>

          <div className="mt-3 border-t border-border pt-3">
            {isLoading ? (
              <Loader2 className="size-4 animate-spin text-muted-foreground" aria-label={t("feather-nav-session-checking")} />
            ) : me?.is_authenticated ? (
              <div className="flex items-center justify-between gap-2">
                <Link href={profileHref} className="flex min-w-0 items-center gap-2 font-medium hover:text-primary">
                  <span className="truncate">{me.wiki_username}</span>
                  <UserBadge username={me.wiki_username} role={me.role} />
                </Link>
                <Button variant="ghost" size="sm" onClick={handleLogout} className="text-destructive hover:text-destructive">
                  <LogOut />
                  {t("feather-nav-logout")}
                </Button>
              </div>
            ) : (
              <Link href={login} className={buttonVariants({ className: "w-full h-10" })}>
                <WikimediaLogoIcon className="size-4" />
                {t("feather-nav-login")}
              </Link>
            )}
          </div>
        </div>
      )}
    </header>
  );
}
