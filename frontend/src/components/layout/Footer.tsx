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

  const links: [string, string][] = [
    ["https://github.com/RIFAT712/Feather#readme", "feather-footer-link-about"],
    ["https://meta.wikimedia.org/wiki/Privacy_policy", "feather-footer-link-privacy"],
    ["https://wikitech.wikimedia.org/wiki/Portal:Toolforge", "feather-footer-link-toolforge"],
    ["https://github.com/RIFAT712/Feather", "feather-footer-link-developers"],
    ["https://github.com/RIFAT712/Feather/issues", "feather-footer-link-issues"],
    ["https://www.mediawiki.org/wiki/Code_of_Conduct", "feather-footer-link-coc"],
  ];
  const credits: [string, string, string, string][] = [
    ["https://meta.wikimedia.org/wiki/Bangla_WikiConnect", "/icons/wikiconnect.svg", "feather-footer-wikiconnect-sub", "feather-footer-wikiconnect"],
    ["https://wikitech.wikimedia.org/wiki/Portal:Cloud_Services", "/icons/projects/wikimedia.svg", "feather-footer-wmcs-sub", "feather-footer-wmcs-name"],
  ];

  return (
    <footer className="mt-auto w-full border-t border-border text-muted-foreground">
      <div className="mx-auto w-full max-w-7xl space-y-4 px-4 py-6 sm:px-6 lg:px-8">
        <div className="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
          <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
            <span className="flex items-center gap-1.5 text-foreground">
              <Feather className="size-4 text-primary" aria-hidden="true" />
              <span className="font-heading font-semibold">{t("feather-title")}</span>
            </span>
            <nav className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
              {links.map(([href, key]) => (
                <a key={key} href={href} target="_blank" rel="noopener noreferrer" className="hover:text-foreground transition-colors">
                  {t(key)}
                </a>
              ))}
              <Link href="/license" className="hover:text-foreground transition-colors">
                {t("feather-footer-link-license")}
              </Link>
            </nav>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {credits.map(([href, icon, sub, name]) => (
              <a
                key={name}
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-2 rounded-md border border-border bg-card px-2.5 py-1.5 hover:border-foreground/30 transition-colors"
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

        <p className="border-t border-border pt-4 text-xs leading-relaxed">
          {t("feather-footer-license-prefix")}{" "}
          <a href="https://creativecommons.org/licenses/by-sa/4.0/" target="_blank" rel="noopener noreferrer" className="underline hover:text-foreground">
            {t("feather-footer-license-name")}
          </a>
          {t("feather-footer-license-suffix")}
        </p>
      </div>
    </footer>
  );
}
