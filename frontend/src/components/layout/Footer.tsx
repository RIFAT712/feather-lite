"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Feather } from "lucide-react";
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
    <footer className="mt-auto w-full border-t border-border/70 bg-card bg-gradient-to-b from-foreground/[0.035] to-background/40 text-muted-foreground inset-shadow-highlight">
      <div className="mx-auto w-full max-w-7xl px-4 pt-8 pb-6 sm:px-6 lg:px-8">
        <div className="grid gap-8 sm:grid-cols-2 lg:grid-cols-[1.4fr_1fr_1fr_auto]">
          <div className="space-y-3 sm:col-span-2 lg:col-span-1">
            <Link href="/" className="inline-flex items-center gap-2 text-foreground hover:text-primary transition-colors">
              <span className="flex size-7 items-center justify-center rounded-lg bg-primary text-primary-foreground shadow-xs inset-shadow-highlight">
                <Feather className="size-4" aria-hidden="true" />
              </span>
              <span className="font-heading text-lg font-semibold tracking-tight">{t("feather-title")}</span>
            </Link>
            <p className="max-w-xs text-sm leading-relaxed text-pretty">{t("feather-footer-tagline")}</p>
          </div>

          {groups.map(([heading, items]) => (
            <nav key={heading} aria-label={t(heading)} className="space-y-3">
              <h2 className="text-xs font-semibold uppercase tracking-wider text-foreground">{t(heading)}</h2>
              <ul className="space-y-2 text-sm">
                {items.map(([href, key, internal]) => (
                  <li key={key}>
                    {internal ? (
                      <Link href={href} className={linkClass}>{t(key)}</Link>
                    ) : (
                      <a href={href} target="_blank" rel="noopener noreferrer" className={linkClass}>{t(key)}</a>
                    )}
                  </li>
                ))}
              </ul>
            </nav>
          ))}

          <div className="flex flex-col gap-2 sm:col-span-2 sm:flex-row sm:flex-wrap lg:col-span-1 lg:flex-col">
            {credits.map(([href, icon, sub, name]) => (
              <a
                key={name}
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-2.5 rounded-lg bg-background px-3 py-2 ring-1 ring-border/70 shadow-xs inset-shadow-highlight transition-all hover:-translate-y-px hover:shadow-sm hover:ring-border focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <img src={icon} alt="" width={22} height={22} loading="lazy" decoding="async" className="h-5 w-auto shrink-0" />
                <span className="flex flex-col leading-tight">
                  <span className="text-[11px]">{t(sub)}</span>
                  <span className="text-xs font-semibold text-foreground">{t(name)}</span>
                </span>
              </a>
            ))}
          </div>
        </div>

        <p className="mt-8 border-t border-border/60 pt-4 text-xs leading-relaxed">
          {t("feather-footer-license-prefix")}{" "}
          <a href="https://creativecommons.org/licenses/by-sa/4.0/" target="_blank" rel="noopener noreferrer" className="underline underline-offset-2 hover:text-foreground">
            {t("feather-footer-license-name")}
          </a>
          {t("feather-footer-license-suffix")}
        </p>
      </div>
    </footer>
  );
}
