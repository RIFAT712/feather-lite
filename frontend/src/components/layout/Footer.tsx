"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { BrandMark } from "@/components/feather/BrandMark";
import { useI18n } from "@/i18n/I18nContext";

export default function Footer() {
  const pathname = usePathname();
  const { t } = useI18n();

  if (
    pathname &&
    (/\/contests\/[^/]+\/review(?:\/|$)/.test(pathname) ||
      pathname === "/login" ||
      pathname.startsWith("/login/"))
  ) {
    return null;
  }

  // [href, label key, internal?]
  const groups: [string, [string, string, boolean?][]][] = [
    [
      "feather-footer-group-project",
      [
        ["https://github.com/RIFAT712/Feather#readme", "feather-footer-link-about"],
        ["https://github.com/RIFAT712/Feather", "feather-footer-link-developers"],
        ["https://github.com/RIFAT712/Feather/issues", "feather-footer-link-issues"],
        ["/license", "feather-footer-link-license", true],
      ],
    ],
    [
      "feather-footer-group-wikimedia",
      [
        ["https://meta.wikimedia.org/wiki/Privacy_policy", "feather-footer-link-privacy"],
        ["https://www.mediawiki.org/wiki/Code_of_Conduct", "feather-footer-link-coc"],
        ["https://wikitech.wikimedia.org/wiki/Portal:Toolforge", "feather-footer-link-toolforge"],
      ],
    ],
  ];
  const credits: [string, string, string, string][] = [
    ["https://meta.wikimedia.org/wiki/Bangla_WikiConnect", "/icons/wikiconnect.svg", "feather-footer-wikiconnect-sub", "feather-footer-wikiconnect"],
    ["https://wikitech.wikimedia.org/wiki/Portal:Cloud_Services", "/icons/projects/wikimedia.svg", "feather-footer-wmcs-sub", "feather-footer-wmcs-name"],
  ];
  const linkClass = "rounded-sm hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

  return (
    // A raised band lit from the top, like the cards, so the page ends on a surface.
    // Compact: brand and credits on one row, every link on one wrapping row below.
    <footer className="mt-auto w-full border-t border-border/70 bg-card bg-gradient-to-b from-foreground/[0.035] to-background/40 text-muted-foreground inset-shadow-highlight">
      <div className="mx-auto w-full max-w-7xl space-y-4 px-4 py-5 sm:px-6 lg:px-8">
        <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
          <div className="flex min-w-0 items-center gap-3">
            <Link href="/" className="inline-flex shrink-0 items-center gap-2 text-foreground hover:text-primary transition-colors">
              <BrandMark className="size-6 shrink-0" />
              <span className="font-heading text-base font-semibold tracking-tight">{t("feather-title")}</span>
            </Link>
            <p className="hidden text-sm text-pretty md:block">{t("feather-footer-tagline")}</p>
          </div>
          <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
            {credits.map(([href, icon, sub, name]) => (
              <a key={name} href={href} target="_blank" rel="noopener noreferrer" className={`inline-flex items-center gap-2 ${linkClass}`}>
                <img src={icon} alt="" width={20} height={20} loading="lazy" decoding="async" className="h-5 w-auto shrink-0" />
                <span className="flex flex-col leading-tight">
                  <span className="text-[11px]">{t(sub)}</span>
                  <span className="text-xs font-semibold text-foreground">{t(name)}</span>
                </span>
              </a>
            ))}
          </div>
        </div>

        <div className="flex flex-col gap-3 border-t border-border/60 pt-3 text-xs lg:flex-row lg:items-center lg:justify-between">
          <div className="flex flex-wrap gap-x-4 gap-y-2">
          {groups.map(([heading, items]) => (
            <nav key={heading} aria-label={t(heading)} className="contents">
              {items.map(([href, key, internal]) => (
                internal ? (
                  <Link key={key} href={href} className={linkClass}>{t(key)}</Link>
                ) : (
                  <a key={key} href={href} target="_blank" rel="noopener noreferrer" className={linkClass}>{t(key)}</a>
                )
              ))}
            </nav>
          ))}
          </div>
          <p className="leading-relaxed">
            {t("feather-footer-license-prefix")}{" "}
            <a href="https://creativecommons.org/licenses/by-sa/4.0/" target="_blank" rel="noopener noreferrer" className="underline underline-offset-2 hover:text-foreground">
              {t("feather-footer-license-name")}
            </a>
            {t("feather-footer-license-suffix")}
          </p>
        </div>
      </div>
    </footer>
  );
}
