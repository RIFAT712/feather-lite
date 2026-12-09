"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Feather, LogOut, Loader2, Plus, Menu, X, Search, ChevronDown, User } from "lucide-react";
import { WikimediaLogoIcon } from "@/components/icons/CodexIcons";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { fetchMe, fetchAdminOverview, logout, type UserSession } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import LanguageSwitcher from "@/components/layout/LanguageSwitcher";
import ThemeToggle from "@/components/layout/ThemeToggle";
import UserBadge from "@/components/users/UserBadge";
import NotificationBell from "@/components/notifications/NotificationBell";
import { toast } from "sonner";
import { loginHref, requestedLang } from "@/lib/langParam";
import { cn } from "cn";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";

// Contest search in the top bar; results open on Home (/?q=…). "/" focuses it, as on Zury and GitHub.
function NavSearch({ className, autoFocusKey = false }: { className?: string; autoFocusKey?: boolean }) {
  const router = useRouter();
  const { t } = useI18n();
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (!autoFocusKey) return;
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement;
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey || el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName)) return;
      e.preventDefault();
      ref.current?.focus();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [autoFocusKey]);
  return (
    <form
      role="search"
      className={cn("relative", className)}
      onSubmit={(e) => {
        e.preventDefault();
        const q = ref.current?.value.trim();
        router.push(q ? `/?q=${encodeURIComponent(q)}` : "/");
        ref.current?.blur();
      }}
    >
      <Search className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
      <input
        ref={ref}
        type="search"
        name="q"
        placeholder={t("feather-nav-search")}
        aria-label={t("feather-nav-search")}
        className="h-8 w-full rounded-md border border-border bg-muted/50 ps-8 pe-8 text-sm outline-none placeholder:text-muted-foreground focus:bg-background focus:ring-2 focus:ring-ring/40 [&::-webkit-search-cancel-button]:hidden"
      />
      {autoFocusKey && (
        <kbd className="pointer-events-none absolute end-2 top-1/2 -translate-y-1/2 rounded border border-border px-1.5 text-[11px] text-muted-foreground" aria-hidden="true">
          /
        </kbd>
      )}
    </form>
  );
}

export default function Navbar({ initialMe }: { initialMe?: UserSession | null }) {
  const pathname = usePathname() || "/";
  // Keep a ?userlang= the visitor arrived with on the login link (read after
  // mount: the server render has no URL).
  const [reqLang, setReqLang] = useState("");
  useEffect(() => setReqLang(requestedLang()), [pathname]);
  const queryClient = useQueryClient();
  const { t, n } = useI18n();
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const menuButtonRef = useRef<HTMLButtonElement>(null);
  useEffect(() => setMobileMenuOpen(false), [pathname]);
  // Esc closes the mobile menu and puts focus back on its button.
  useEffect(() => {
    if (!mobileMenuOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setMobileMenuOpen(false);
      menuButtonRef.current?.focus();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mobileMenuOpen]);

  const { data: me, isLoading } = useQuery({
    queryKey: ["me"],
    queryFn: fetchMe,
    staleTime: 60 * 1000,
    // From the server render; null means its fetch failed, so ask again here.
    initialData: initialMe ?? undefined,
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
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:absolute focus:start-4 focus:top-2 focus:z-[60] focus:rounded-md focus:bg-primary focus:px-4 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2"
      >
        {t("feather-skip-to-content")}
      </a>
      <div className="mx-auto flex h-14 w-full max-w-7xl items-center gap-4 px-4 sm:px-6 lg:px-8">
        <Link href="/" className="flex shrink-0 items-center gap-2 text-foreground hover:text-primary transition-colors">
          <Feather className="size-5 text-primary" aria-hidden="true" />
          <span className="font-heading text-lg font-semibold tracking-tight">{t("feather-title")}</span>
        </Link>

        <nav aria-label={t("feather-nav-landmark")} className="hidden md:flex items-stretch gap-1 self-stretch">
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
              {!!l.count && (
                <>
                  <Badge variant="destructive" className="h-4 px-1.5 text-[10px]" aria-hidden="true">{n(l.count)}</Badge>
                  <span className="sr-only">{t("feather-nav-pending-count", l.count)}</span>
                </>
              )}
            </Link>
          ))}
        </nav>

        {pathname !== "/" && <NavSearch autoFocusKey className="hidden lg:block w-64 xl:w-80" />}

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
              <DropdownMenu>
                <DropdownMenuTrigger
                  aria-label={t("feather-nav-account-label", me.wiki_username || "")}
                  className="flex h-8 items-center gap-1.5 rounded-md px-2 text-sm font-medium outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring cursor-pointer"
                >
                  <span className="max-w-40 truncate">{me.wiki_username}</span>
                  <UserBadge username={me.wiki_username} role={me.role} />
                  <ChevronDown className="size-3.5 text-muted-foreground" aria-hidden="true" />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-48">
                  <DropdownMenuItem render={<Link href={profileHref} />} className="gap-2 cursor-pointer">
                    <User className="size-4" aria-hidden="true" />
                    {t("feather-nav-profile")}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem onClick={handleLogout} className="gap-2 cursor-pointer text-destructive focus:text-destructive">
                    <LogOut className="size-4" aria-hidden="true" />
                    {t("feather-nav-logout")}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </>
          ) : (
            <Link href={login} className={buttonVariants({ size: "sm" })}>
              <WikimediaLogoIcon className="size-3.5" aria-hidden="true" />
              <span className="hidden xl:inline">{t("feather-nav-login")}</span>
              <span className="xl:hidden">{t("feather-nav-login-short")}</span>
            </Link>
          )}
        </div>

        <div className="ms-auto flex md:hidden items-center gap-1">
          {me?.is_authenticated && <NotificationBell />}
          <Button
            ref={menuButtonRef}
            variant="ghost"
            size="icon"
            onClick={() => setMobileMenuOpen((v) => !v)}
            aria-expanded={mobileMenuOpen}
            aria-controls="feather-mobile-menu"
            aria-label={t("feather-nav-menu")}
          >
            {mobileMenuOpen ? <X className="size-5" aria-hidden="true" /> : <Menu className="size-5" aria-hidden="true" />}
          </Button>
        </div>
      </div>

      {mobileMenuOpen && (
        <div id="feather-mobile-menu" className="md:hidden border-t border-border bg-background px-4 pb-4 pt-3 motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-top-1 motion-safe:duration-150">
          {pathname !== "/" && <NavSearch className="mb-2" />}
          <nav aria-label={t("feather-nav-landmark")} className="flex flex-col">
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
                {!!l.count && (
                <>
                  <Badge variant="destructive" className="h-4 px-1.5 text-[10px]" aria-hidden="true">{n(l.count)}</Badge>
                  <span className="sr-only">{t("feather-nav-pending-count", l.count)}</span>
                </>
              )}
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
                  <LogOut aria-hidden="true" />
                  {t("feather-nav-logout")}
                </Button>
              </div>
            ) : (
              <Link href={login} className={buttonVariants({ className: "w-full h-10" })}>
                <WikimediaLogoIcon className="size-4" aria-hidden="true" />
                {t("feather-nav-login")}
              </Link>
            )}
          </div>
        </div>
      )}
    </header>
  );
}
