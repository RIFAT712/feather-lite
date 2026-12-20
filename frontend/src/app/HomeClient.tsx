"use client";

import { useState, useMemo } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Check, ChevronDown, Compass, Layers, LayoutGrid, BookOpen, PlusCircle, Search, X } from "lucide-react";
import { CodexLanguageIcon } from "@/components/icons/CodexIcons";
import { fetchContests, Contest, GlobalUserProfile, PlatformOverview, UserSession } from "@/lib/api";
import { useI18n } from "@/i18n/I18nContext";
import { getProjectMeta, getLanguageName } from "@/lib/wikis";
import { loginHref } from "@/lib/langParam";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";
import { EmptyState } from "@/components/feather/ui";
import { EmptyNotebookDrawing } from "@/components/feather/illustrations";
import { BrandMark } from "@/components/feather/BrandMark";
import PlatformPulse from "@/components/home/PlatformPulse";
import YourContests from "@/components/home/YourContests";
import { RunningCard, UpcomingCard, EndedRow, contestTimeline } from "@/components/home/ContestCard";

interface HomeClientProps {
  initialContests?: Contest[];
  initialOverview?: PlatformOverview | null;
  /** ?q= from the URL (navbar search). */
  initialQuery?: string;
  /** Signed-in user: hero greeting, their contests, jury-aware card actions. */
  initialMe?: UserSession | null;
  /** The signed-in user's profile, for "Your contests" without a pop-in. */
  initialProfile?: GlobalUserProfile | null;
}

const ENDED_PREVIEW = 5;

export default function HomeClient({ initialContests, initialOverview, initialQuery = "", initialMe, initialProfile }: HomeClientProps) {
  const { t, n, locale } = useI18n();
  const [searchQuery, setSearchQuery] = useState(initialQuery);
  const [statusFilter, setStatusFilter] = useState<"active" | "all" | "ended">(initialQuery ? "all" : "active");
  const [typeFilter, setTypeFilter] = useState<"all" | "campaigns" | "single">("all");
  const [selectedProject, setSelectedProject] = useState<string>("all");
  const [selectedLanguage, setSelectedLanguage] = useState<string>("all");
  const [showAllEnded, setShowAllEnded] = useState(false);
  const username = initialMe?.wiki_username;

  const { data: contests, isLoading, error } = useQuery<Contest[]>({
    queryKey: ["contests"],
    queryFn: fetchContests,
    initialData: initialContests,
    initialDataUpdatedAt: 0,
    staleTime: 0,
    refetchOnMount: "always",
  });

  const uniqueProjects = useMemo(
    () => Array.from(new Set((contests || []).map((c) => getProjectMeta(c.wiki_dbname).id))).sort(),
    [contests]
  );
  const uniqueLanguages = useMemo(
    () => Array.from(new Set((contests || []).map((c) => c.wiki_lang).filter(Boolean) as string[])).sort(),
    [contests]
  );

  // Filter, then split by phase: running (ending soonest first), upcoming (starting soonest), ended (latest first).
  const groups = useMemo(() => {
    const q = searchQuery.toLowerCase().trim();
    const matches = (c: Contest) => {
      if (typeFilter === "campaigns" && !c.is_umbrella) return false;
      if (typeFilter === "single" && c.is_umbrella) return false;
      const meta = getProjectMeta(c.wiki_dbname);
      if (selectedProject !== "all" && meta.id !== selectedProject && c.wiki_dbname !== selectedProject) return false;
      if (selectedLanguage !== "all" && c.wiki_lang !== selectedLanguage) return false;
      if (!q) return true;
      return [c.name, c.code, c.wiki_dbname, c.wiki_lang, c.description, meta.name, meta.nativeName, getLanguageName(c.wiki_lang || "", locale)]
        .some((s) => s?.toLowerCase().includes(q));
    };
    const groups = { running: [] as Contest[], upcoming: [] as Contest[], ended: [] as Contest[] };
    for (const c of contests || []) {
      // Rejected contests never belong on the portal; admins see them on /admin.
      if (c.status === "rejected" || !matches(c)) continue;
      const phase = contestTimeline(c).phase;
      groups[phase === "pending" ? "upcoming" : phase].push(c);
    }
    const at = (d: string) => new Date(d).getTime();
    groups.running.sort((a, b) => at(a.end_date) - at(b.end_date));
    groups.upcoming.sort((a, b) => at(a.start_date) - at(b.start_date));
    groups.ended.sort((a, b) => at(b.end_date) - at(a.end_date));
    return groups;
  }, [contests, typeFilter, selectedProject, selectedLanguage, searchQuery, locale]);

  const activeFilters = (typeFilter !== "all" ? 1 : 0) + (selectedProject !== "all" ? 1 : 0) + (selectedLanguage !== "all" ? 1 : 0);
  const filtering = activeFilters > 0 || !!searchQuery.trim() || statusFilter !== "active";
  const resetFilters = () => {
    setSearchQuery("");
    setStatusFilter("active");
    setTypeFilter("all");
    setSelectedProject("all");
    setSelectedLanguage("all");
  };


  // The status tabs pick which sections show. Active = running and upcoming,
  // plus the most recent ended contests, so the page is never one lone card
  // between seasons.
  const running = statusFilter === "ended" ? [] : groups.running;
  const upcoming = statusFilter === "ended" ? [] : groups.upcoming;
  const ended = groups.ended;
  const total = running.length + upcoming.length + ended.length;
  const canCapEnded = statusFilter === "active" || !filtering;
  const shownEnded = canCapEnded && !showAllEnded ? ended.slice(0, ENDED_PREVIEW) : ended;

  return (
    <div className="container mx-auto px-4 sm:px-6 lg:px-8 py-5 sm:py-6 max-w-7xl">
      {/* Hero: who you are here and what to do next. A soft accent glow and the
          logo's quill give it depth without a pattern. */}
      <section className="relative overflow-hidden rounded-2xl bg-card ring-1 ring-border/70 shadow-sm inset-shadow-highlight">
        <div aria-hidden="true" className="pointer-events-none absolute inset-0 bg-radial-[at_100%_0%] from-primary/14 via-primary/[0.04] via-45% to-transparent to-70%" />
        <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 bottom-0 h-1/2 bg-gradient-to-t from-background/60 to-transparent" />
        {/* The logo's quill in full colour behind a frosted veil: solid card colour on
            the text side, thinning to the right so the quill shows at the edge. Wide
            screens only: on phones it would sit under the text. */}
        <BrandMark className="pointer-events-none absolute -top-[18%] right-[4%] hidden aspect-[574/715] h-[150%] w-auto rotate-[10deg] md:block" />
        <div aria-hidden="true" className="pointer-events-none absolute inset-0 hidden bg-linear-to-r from-card via-card/90 via-45% to-card/45 backdrop-blur-[1.5px] md:block" />
        <div className="relative max-w-xl px-5 py-8 sm:px-8 sm:py-10">
          <h1 className="text-2xl sm:text-4xl font-bold tracking-tight text-foreground text-balance">
            {username ? t("feather-home-hero-greeting", username) : t("feather-home-hero-title")}
          </h1>
          <p className="mt-2 max-w-md text-sm sm:text-base text-muted-foreground text-pretty">{t("feather-contests-subheading")}</p>

          {username && <YourContests username={username} initialProfile={initialProfile} contests={contests} />}

          <div className="mt-6 flex flex-wrap items-center gap-2">
            {username ? (
              <Link href="/contests/new" className={buttonVariants({ variant: "outline", className: "h-9 px-4 gap-1.5" })}>
                <PlusCircle className="h-4 w-4" />
                {t("feather-nav-create-contest")}
              </Link>
            ) : (
              <>
                <Link href={loginHref("/")} className={buttonVariants({ className: "h-9 px-4" })}>
                  {t("feather-nav-login")}
                </Link>
                <a href="#contests" className={buttonVariants({ variant: "outline", className: "h-9 px-4 gap-1.5" })}>
                  <Compass className="h-4 w-4" />
                  {t("feather-home-browse")}
                </a>
              </>
            )}
          </div>
        </div>
      </section>

      {!username && <HowItWorks />}

      <div className="mt-6">
        <PlatformPulse initialOverview={initialOverview} />
      </div>

      {/* 2. Unified Toolbar Block */}
      <div id="contests" className="mt-8 scroll-mt-20 flex flex-col md:flex-row items-stretch md:items-center justify-between gap-2.5">
        {/* Search Input (Full width on mobile, bounded on desktop) */}
        <div className="relative w-full md:w-72 lg:w-80 shrink-0">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground pointer-events-none" />
          <Input
            type="text"
            placeholder={t("feather-search-specific-comp")}
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="pl-8 pr-7 h-8 text-xs bg-muted/20 border-border/70 focus:bg-background rounded-md transition-colors w-full"
          />
          {searchQuery && (
            <button
              type="button"
              onClick={() => setSearchQuery("")}
              aria-label={t("feather-home-clear-search")}
              className="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground p-0.5 cursor-pointer"
            >
              <X className="h-3 w-3" />
            </button>
          )}
        </div>

        {/* Filters and Controls (Responsive: clean toolbar on desktop, full width on mobile) */}
        <div className="flex flex-col sm:flex-row sm:items-center gap-2 w-full md:w-auto">
          {/* Status Segmented Control */}
          <div className="inline-flex items-center rounded-md border border-border/70 bg-muted/30 p-0.5 text-xs font-medium w-full sm:w-auto shrink-0 justify-center sm:justify-start">
            <button
              type="button"
              onClick={() => setStatusFilter("active")}
              className={`flex-1 sm:flex-initial px-3 py-1 rounded-sm text-xs transition-colors cursor-pointer text-center whitespace-nowrap ${
                statusFilter === "active"
                  ? "bg-background text-foreground shadow-2xs font-semibold"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {t("feather-home-filter-active")}
            </button>
            <button
              type="button"
              onClick={() => setStatusFilter("all")}
              className={`flex-1 sm:flex-initial px-3 py-1 rounded-sm text-xs transition-colors cursor-pointer text-center whitespace-nowrap ${
                statusFilter === "all"
                  ? "bg-background text-foreground shadow-2xs font-semibold"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {t("feather-home-filter-all")}
            </button>
            <button
              type="button"
              onClick={() => setStatusFilter("ended")}
              className={`flex-1 sm:flex-initial px-3 py-1 rounded-sm text-xs transition-colors cursor-pointer text-center whitespace-nowrap ${
                statusFilter === "ended"
                  ? "bg-background text-foreground shadow-2xs font-semibold"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {t("feather-home-filter-ended")}
            </button>
          </div>

          {/* Dimension Filters: Type, Project, Language */}
          <div className="flex flex-wrap items-center gap-1.5 w-full sm:w-auto sm:flex-nowrap shrink-0">
            {/* Format / Type Filter Dropdown */}
            <DropdownMenu>
              <DropdownMenuTrigger
                className={`inline-flex items-center justify-between sm:justify-start gap-1 sm:gap-1.5 h-8 px-2 sm:px-2.5 text-xs font-medium rounded-md border transition-colors shadow-2xs select-none outline-none focus-visible:ring-1 focus-visible:ring-ring cursor-pointer whitespace-nowrap flex-1 sm:flex-none ${
                  typeFilter !== "all"
                    ? "border-primary/50 bg-primary/5 text-primary"
                    : "border-border/70 bg-background text-foreground hover:bg-muted/80"
                }`}
                aria-label={t("feather-filter-type")}
              >
                <div className="flex items-center gap-1.5 min-w-0">
                  {typeFilter === "all" && <LayoutGrid className="h-3.5 w-3.5 opacity-75 shrink-0" />}
                  {typeFilter === "campaigns" && <Layers className="h-3.5 w-3.5 shrink-0" />}
                  {typeFilter === "single" && <BookOpen className="h-3.5 w-3.5 shrink-0" />}
                  <span className="whitespace-nowrap">
                    {typeFilter === "all" && t("feather-filter-all-types")}
                    {typeFilter === "campaigns" && t("feather-filter-type-campaigns")}
                    {typeFilter === "single" && t("feather-filter-type-single")}
                  </span>
                </div>
                <ChevronDown className="h-3 w-3 opacity-60 ms-0.5 shrink-0" />
              </DropdownMenuTrigger>

              <DropdownMenuContent align="start" className="w-48 p-1 rounded-lg shadow-md border bg-popover z-50">
                <DropdownMenuItem
                  onClick={() => setTypeFilter("all")}
                  className="flex items-center justify-between py-1.5 px-2 cursor-pointer font-medium text-xs rounded-md"
                >
                  <div className="flex items-center gap-2">
                    <LayoutGrid className={`h-3.5 w-3.5 shrink-0 ${typeFilter === "all" ? "text-primary" : "text-muted-foreground"}`} />
                    <span className={typeFilter === "all" ? "font-bold text-foreground" : "text-muted-foreground"}>
                      {t("feather-filter-all-types")}
                    </span>
                  </div>
                  {typeFilter === "all" && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                </DropdownMenuItem>

                <DropdownMenuSeparator className="my-1" />

                <DropdownMenuItem
                  onClick={() => setTypeFilter("campaigns")}
                  className="flex items-center justify-between py-1.5 px-2 cursor-pointer font-medium text-xs rounded-md"
                >
                  <div className="flex items-center gap-2">
                    <Layers className={`h-3.5 w-3.5 shrink-0 ${typeFilter === "campaigns" ? "text-primary" : "text-muted-foreground"}`} />
                    <span className={typeFilter === "campaigns" ? "font-bold text-foreground" : "text-muted-foreground"}>
                      {t("feather-filter-type-campaigns")}
                    </span>
                  </div>
                  {typeFilter === "campaigns" && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                </DropdownMenuItem>

                <DropdownMenuItem
                  onClick={() => setTypeFilter("single")}
                  className="flex items-center justify-between py-1.5 px-2 cursor-pointer font-medium text-xs rounded-md"
                >
                  <div className="flex items-center gap-2">
                    <BookOpen className={`h-3.5 w-3.5 shrink-0 ${typeFilter === "single" ? "text-primary" : "text-muted-foreground"}`} />
                    <span className={typeFilter === "single" ? "font-bold text-foreground" : "text-muted-foreground"}>
                      {t("feather-filter-type-single")}
                    </span>
                  </div>
                  {typeFilter === "single" && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>

            {/* Project Filter Dropdown */}
            <DropdownMenu>
              <DropdownMenuTrigger
                className={`inline-flex items-center justify-between sm:justify-start gap-1 sm:gap-1.5 h-8 px-2 sm:px-2.5 text-xs font-medium rounded-md border transition-colors shadow-2xs select-none outline-none focus-visible:ring-1 focus-visible:ring-ring cursor-pointer whitespace-nowrap flex-1 sm:flex-none ${
                  selectedProject !== "all"
                    ? "border-primary/50 bg-primary/5 text-primary"
                    : "border-border/70 bg-background text-foreground hover:bg-muted/80"
                }`}
                aria-label={t("feather-filter-project")}
              >
                <div className="flex items-center gap-1 min-w-0">
                  {selectedProject === "all" ? (
                    <>
                      <img
                        src="/icons/projects/wikimedia.svg"
                        alt=""
                        className="h-3.5 w-3.5 object-contain opacity-75 shrink-0"
                      />
                      <span className="whitespace-nowrap">{t("feather-filter-all-projects")}</span>
                    </>
                  ) : (
                    (() => {
                      const meta = getProjectMeta(selectedProject);
                      const label = t(`feather-project-${meta.id}`) || (locale === "bn" ? meta.nativeName : meta.name);
                      return (
                        <>
                          <img
                            src={meta.icon}
                            alt=""
                            className="h-3.5 w-3.5 object-contain shrink-0"
                            onError={(e) => {
                              e.currentTarget.src = "/icons/projects/wikipedia.svg";
                            }}
                          />
                          <span className="font-semibold text-foreground truncate">{label}</span>
                        </>
                      );
                    })()
                  )}
                </div>
                <ChevronDown className="h-3 w-3 opacity-60 ms-0.5 shrink-0" />
              </DropdownMenuTrigger>

              <DropdownMenuContent align="start" className="w-48 p-1 rounded-lg shadow-md border bg-popover z-50">
                <DropdownMenuItem
                  onClick={() => setSelectedProject("all")}
                  className="flex items-center justify-between py-1.5 px-2 cursor-pointer font-medium text-xs rounded-md"
                >
                  <div className="flex items-center gap-2">
                    <img
                      src="/icons/projects/wikimedia.svg"
                      alt=""
                      className="h-3.5 w-3.5 object-contain shrink-0"
                    />
                    <span className={selectedProject === "all" ? "font-bold text-foreground" : "text-muted-foreground"}>
                      {t("feather-filter-all-projects")}
                    </span>
                  </div>
                  {selectedProject === "all" && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                </DropdownMenuItem>

                <DropdownMenuSeparator className="my-1" />

                {uniqueProjects.map((p) => {
                  const meta = getProjectMeta(p);
                  const isSelected = selectedProject === p;
                  const label = t(`feather-project-${meta.id}`) || (locale === "bn" ? meta.nativeName : meta.name);
                  return (
                    <DropdownMenuItem
                      key={p}
                      onClick={() => setSelectedProject(p)}
                      className="flex items-center justify-between py-1.5 px-2 cursor-pointer font-medium text-xs rounded-md"
                    >
                      <div className="flex items-center gap-2">
                        <img
                          src={meta.icon}
                          alt=""
                          className="h-3.5 w-3.5 object-contain shrink-0"
                          onError={(e) => {
                            e.currentTarget.src = "/icons/projects/wikipedia.svg";
                          }}
                        />
                        <span className={isSelected ? "font-bold text-foreground" : "text-muted-foreground"}>
                          {label}
                        </span>
                      </div>
                      {isSelected && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                    </DropdownMenuItem>
                  );
                })}
              </DropdownMenuContent>
            </DropdownMenu>

            {/* Language Filter Dropdown */}
            <DropdownMenu>
              <DropdownMenuTrigger
                className={`inline-flex items-center justify-between sm:justify-start gap-1 sm:gap-1.5 h-8 px-2 sm:px-2.5 text-xs font-medium rounded-md border transition-colors shadow-2xs select-none outline-none focus-visible:ring-1 focus-visible:ring-ring cursor-pointer whitespace-nowrap flex-1 sm:flex-none ${
                  selectedLanguage !== "all"
                    ? "border-primary/50 bg-primary/5 text-primary"
                    : "border-border/70 bg-background text-foreground hover:bg-muted/80"
                }`}
                aria-label={t("feather-filter-language")}
              >
                <div className="flex items-center gap-1 min-w-0">
                  <CodexLanguageIcon className="h-3.5 w-3.5 opacity-75 shrink-0" />
                  {selectedLanguage === "all" ? (
                    <span className="whitespace-nowrap">{t("feather-filter-all-languages")}</span>
                  ) : (
                    (() => {
                      const langName = getLanguageName(selectedLanguage, locale);
                      return (
                        <span className="font-semibold text-foreground truncate">
                          {langName} ({selectedLanguage.toUpperCase()})
                        </span>
                      );
                    })()
                  )}
                </div>
                <ChevronDown className="h-3 w-3 opacity-60 ms-0.5 shrink-0" />
              </DropdownMenuTrigger>

              <DropdownMenuContent align="end" className="w-56 max-h-72 overflow-y-auto p-1 rounded-lg shadow-md border bg-popover z-50">
                <DropdownMenuItem
                  onClick={() => setSelectedLanguage("all")}
                  className="flex items-center justify-between py-1.5 px-2 cursor-pointer font-medium text-xs rounded-md"
                >
                  <div className="flex items-center gap-2">
                    <CodexLanguageIcon className="h-3.5 w-3.5 opacity-70 shrink-0" />
                    <span className={selectedLanguage === "all" ? "font-bold text-foreground" : "text-muted-foreground"}>
                      {t("feather-filter-all-languages")}
                    </span>
                  </div>
                  {selectedLanguage === "all" && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                </DropdownMenuItem>

                <DropdownMenuSeparator className="my-1" />

                {uniqueLanguages.map((lang) => {
                  const isSelected = selectedLanguage === lang;
                  const langName = getLanguageName(lang, locale);
                  return (
                    <DropdownMenuItem
                      key={lang}
                      onClick={() => setSelectedLanguage(lang)}
                      className="flex items-center justify-between py-1.5 px-2 cursor-pointer font-medium text-xs rounded-md"
                    >
                      <div className="flex items-center gap-2">
                        <span className={isSelected ? "font-bold text-foreground" : "text-muted-foreground"}>
                          {langName}
                        </span>
                        <span className="text-[10px] font-mono text-muted-foreground bg-muted/70 px-1 py-0.5 rounded">
                          {lang.toUpperCase()}
                        </span>
                      </div>
                      {isSelected && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                    </DropdownMenuItem>
                  );
                })}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      </div>

      {/* 3. Subtle Results Counter */}
      {(searchQuery || selectedProject !== "all" || selectedLanguage !== "all" || statusFilter !== "active" || typeFilter !== "all") && (
        <div className="mt-2.5 flex items-center justify-between text-xs text-muted-foreground flex-wrap gap-2">
          <span>
            {t("feather-home-showing-count", n(total))}
          </span>
          <button
            type="button"
            onClick={resetFilters}
            className="text-primary hover:underline cursor-pointer font-medium text-xs whitespace-nowrap"
          >
            {t("feather-home-clear-filters")}
          </button>
        </div>
      )}


      {isLoading ? (
        <div className="mt-6 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {[1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-60 rounded-xl" />
          ))}
        </div>
      ) : error ? (
        <div className="mt-6 rounded-xl bg-destructive/5 p-8 text-center ring-1 ring-destructive/20">
          <p className="text-sm font-medium text-destructive">{t("feather-home-load-failed")}</p>
          <Button variant="outline" size="sm" className="mt-3" onClick={() => window.location.reload()}>
            {t("feather-home-retry")}
          </Button>
        </div>
      ) : total === 0 ? (
        <EmptyState
          className="mt-6"
          illustration={<EmptyNotebookDrawing />}
          title={t("feather-home-search-empty-title")}
          description={t("feather-home-search-empty-desc", searchQuery)}
          action={
            filtering ? (
              <Button variant="outline" size="sm" onClick={resetFilters}>
                {t("feather-home-clear-filters")}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="mt-6 space-y-10">
          {running.length > 0 && (
            <section aria-labelledby="home-running">
              <SectionHeading id="home-running" title={t("feather-home-section-running")} count={n(running.length)} />
              <div className="mt-3 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
                {running.map((c) => (
                  // A lone running contest fills its row instead of leaving two thirds blank.
                  <div key={c.id} className={running.length === 1 ? "md:col-span-2 lg:col-span-3" : "contents"}>
                    <RunningCard c={c} username={username} />
                  </div>
                ))}
              </div>
            </section>
          )}

          {upcoming.length > 0 && (
            <section aria-labelledby="home-upcoming">
              <SectionHeading id="home-upcoming" title={t("feather-home-section-upcoming")} count={n(upcoming.length)} />
              <div className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                {upcoming.map((c) => (
                  <UpcomingCard key={c.id} c={c} />
                ))}
              </div>
            </section>
          )}

          {ended.length > 0 && (
            <section aria-labelledby="home-ended">
              <SectionHeading id="home-ended" title={t("feather-home-section-ended")} count={n(ended.length)} />
              <ul className="mt-3 divide-y divide-border/70 overflow-hidden rounded-xl bg-card ring-1 ring-border/70 shadow-xs">
                {shownEnded.map((c) => (
                  <EndedRow key={c.id} c={c} />
                ))}
              </ul>
              {canCapEnded && ended.length > ENDED_PREVIEW && (
                <button
                  type="button"
                  onClick={() => setShowAllEnded((v) => !v)}
                  className="mt-3 text-sm font-medium text-primary hover:underline underline-offset-2"
                >
                  {showAllEnded ? t("feather-home-show-fewer") : t("feather-home-show-all-ended", n(ended.length))}
                </button>
              )}
            </section>
          )}
        </div>
      )}
    </div>
  );
}

// Three steps for visitors who are not logged in; one compact row on desktop.
function HowItWorks() {
  const { t, n } = useI18n();
  return (
    <section aria-labelledby="home-how" className="mt-4">
      <h2 id="home-how" className="sr-only">{t("feather-home-how-title")}</h2>
      <ol className="grid gap-2 sm:grid-cols-3">
        {[1, 2, 3].map((i) => (
          <li key={i} className="flex items-start gap-3 rounded-xl bg-card px-3.5 py-3 ring-1 ring-border/70 shadow-xs">
            <span className="grid size-6 shrink-0 place-items-center rounded-full bg-primary text-[11px] font-semibold text-primary-foreground shadow-xs inset-shadow-highlight tabular-nums">
              {n(i)}
            </span>
            <span className="min-w-0">
              <span className="block text-sm font-medium text-foreground">{t(`feather-home-how-${i}-title`)}</span>
              <span className="block text-xs text-muted-foreground text-pretty">{t(`feather-home-how-${i}-desc`)}</span>
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}

function SectionHeading({ id, title, count }: { id: string; title: string; count: string }) {
  return (
    <div className="flex items-center gap-2.5">
      <h2 id={id} className="text-lg font-semibold tracking-tight text-foreground">
        {title}
      </h2>
      <span className="inline-flex items-center rounded-full bg-muted px-2 py-0.5 text-[11px] font-medium tabular-nums text-muted-foreground ring-1 ring-inset ring-border">
        {count}
      </span>
    </div>
  );
}
