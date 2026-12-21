"use client";

import React, {
  createContext,
  useContext,
  useState,
  useEffect,
  ReactNode,
  useCallback,
  useMemo,
} from "react";
import Banana from "banana-i18n";
import enMessages from "./en.json";
import { supportedLanguages, resolveLocale, type SupportedLanguage } from "./locales";
import {
  formatLocaleNumber,
  formatLocaleDate,
  convertDigits as convertDigitsRaw,
  parseLocaleDigits,
} from "./numbers";
import { isRtlLocale, getLocaleDirection } from "./rtl";

export type Locale = string;

export { supportedLanguages, resolveLocale };
export type { SupportedLanguage };

export interface I18nContextType {
  locale: string;
  setLocale: (locale: string) => void;
  supportedLanguages: SupportedLanguage[];
  t: (key: string, ...params: (string | number | bigint)[]) => string;
  formatNumber: (value: number | bigint | string, options?: Intl.NumberFormatOptions) => string;
  n: (value: number | bigint | string, options?: Intl.NumberFormatOptions) => string;
  formatDate: (date: Date | string | number, options?: Intl.DateTimeFormatOptions) => string;
  convertDigits: (text: string | number | bigint) => string;
  parseDigits: (text: string) => string;
  isRtl: boolean;
  dir: "ltr" | "rtl";
}

// Module-level in-memory cache for loaded message files
const messageCache = new Map<string, Record<string, string>>();
messageCache.set("en", enMessages as unknown as Record<string, string>);

/** A Banana instance for a locale whose messages are already in messageCache. */
function makeBanana(locale: string): Banana {
  const b = new Banana("en", {
    finalFallback: "en",
    messages: { en: messageCache.get("en")! },
  });
  const msgs = messageCache.get(locale);
  if (locale !== "en" && msgs) {
    b.load(msgs, locale);
    b.setLocale(locale);
  }
  return b;
}

/** Puts a locale's messages into messageCache; false if they cannot be loaded. */
async function loadLocaleMessages(targetLocale: string): Promise<boolean> {
  if (messageCache.has(targetLocale)) return true;
  try {
    const mod = await import(`./${targetLocale}.json`);
    messageCache.set(targetLocale, (mod.default || mod) as Record<string, string>);
    return true;
  } catch (err) {
    console.warn(`[i18n] Failed to dynamically load messages for locale "${targetLocale}":`, err);
    return false;
  }
}

const defaultContextValue: I18nContextType = {
  locale: "en",
  setLocale: () => {},
  supportedLanguages,
  t: (key) => key,
  formatNumber: (val) => String(val),
  n: (val) => String(val),
  formatDate: (date) => String(date),
  convertDigits: (val) => String(val),
  parseDigits: (val) => String(val),
  isRtl: false,
  dir: "ltr",
};

const I18nContext = createContext<I18nContextType>(defaultContextValue);

export function I18nProvider({
  children,
  initialLocale = "en",
  initialMessages = null,
}: {
  children: ReactNode;
  /** Locale the server rendered with (i18n/server.ts), so hydration matches. */
  initialLocale?: string;
  initialMessages?: Record<string, string> | null;
}) {
  const [locale, setLocaleState] = useState<string>(initialMessages ? initialLocale : "en");
  const [loadedVersion, setLoadedVersion] = useState<number>(0);

  // One Banana instance per locale, never mutated after creation: page
  // sections that hydrate later keep translating with the instance of their
  // render, so they match the server HTML until React re-renders them.
  const [banana, setBanana] = useState<Banana>(() => {
    if (initialMessages && initialLocale !== "en") messageCache.set(initialLocale, initialMessages);
    return makeBanana(initialMessages ? initialLocale : "en");
  });

  const switchTo = useCallback((target: string) => {
    setBanana(makeBanana(target));
    setLocaleState(target);
    setLoadedVersion((v) => v + 1);
    document.documentElement.lang = target;
    document.documentElement.dir = getLocaleDirection(target);
  }, []);

  useEffect(() => {
    try {
      // 1. Check URL query params for ?userlang=... or ?uselang=... (Wikimedia standard)
      let urlLang: string | null = null;
      if (typeof window !== "undefined") {
        const params = new URLSearchParams(window.location.search);
        urlLang = params.get("userlang") || params.get("uselang");
      }

      let resolved = resolveLocale(urlLang);
      if (resolved) {
        // Explicitly requested in URL query: save immediately so it persists!
        try {
          localStorage.setItem("feather_lang", resolved);
          document.cookie = `feather_lang=${resolved};path=/;max-age=31536000;SameSite=Lax`;
        } catch {
          // ignore
        }
      } else if (urlLang && urlLang.trim()) {
        // A language was asked for but the UI is not translated into it
        // (e.g. ?userlang=uz from a meta-wiki link): use English, as
        // MediaWiki does, instead of the saved or browser language (which
        // showed Bengali to Uzbek participants). Not saved, so the visitor's
        // own choice is kept for later visits.
        resolved = "en";
      } else {
        // 2. Fall back to saved localStorage preference
        const saved = localStorage.getItem("feather_lang");
        resolved = resolveLocale(saved);
        // Choices saved before the cookie existed: copy it to the cookie, so
        // the server renders this language from the next page load on.
        if (resolved && !document.cookie.split("; ").some((c) => c === `feather_lang=${resolved}`)) {
          document.cookie = `feather_lang=${resolved};path=/;max-age=31536000;SameSite=Lax`;
        }

        // 3. Fall back to browser language
        if (!resolved && typeof navigator !== "undefined") {
          const browserLangs = navigator.languages?.length ? navigator.languages : [navigator.language];
          for (const lang of browserLangs) {
            resolved = resolveLocale(lang);
            if (resolved) break;
          }
        }
      }

      const clientLocale = resolved || "en";
      if (clientLocale !== banana.locale) {
        // The server rendered another language (e.g. no cookie yet).
        loadLocaleMessages(clientLocale).then((ok) => switchTo(ok ? clientLocale : "en"));
      }
    } catch {
      // In SSR or restricted storage environments
    }
    // Once, after hydration: later changes go through setLocale.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const setLocale = useCallback(
    async (newLocale: string) => {
      let resolved = resolveLocale(newLocale) || "en";
      if (!(await loadLocaleMessages(resolved))) resolved = "en";
      switchTo(resolved);

      try {
        localStorage.setItem("feather_lang", resolved);
        document.cookie = `feather_lang=${resolved};path=/;max-age=31536000;SameSite=Lax`;
        // A ?uselang= / ?userlang= in the address would win again on reload
        // and undo this choice, so drop it from the URL.
        const url = new URL(window.location.href);
        if (url.searchParams.has("uselang") || url.searchParams.has("userlang")) {
          url.searchParams.delete("uselang");
          url.searchParams.delete("userlang");
          window.history.replaceState(window.history.state, "", url);
        }
      } catch {
        // ignore
      }
    },
    [switchTo]
  );

  // Listen for dynamic popstate / URL query changes with ?userlang=... or ?uselang=...
  useEffect(() => {
    const handleUrlQueryChange = () => {
      try {
        if (typeof window === "undefined") return;
        const params = new URLSearchParams(window.location.search);
        const urlLang = params.get("userlang") || params.get("uselang");
        if (urlLang) {
          const resolved = resolveLocale(urlLang);
          if (resolved && resolved !== locale) {
            setLocale(resolved);
          } else if (!resolved && locale !== "en") {
            // Unsupported language asked for: English for this page, not saved.
            switchTo("en");
          }
        }
      } catch {
        // ignore
      }
    };

    window.addEventListener("popstate", handleUrlQueryChange);
    return () => window.removeEventListener("popstate", handleUrlQueryChange);
  }, [locale, setLocale, switchTo]);

  const formatNumber = useCallback(
    (value: number | bigint | string, options?: Intl.NumberFormatOptions): string => {
      return formatLocaleNumber(value, locale, options);
    },
    [locale]
  );

  const formatDate = useCallback(
    (date: Date | string | number, options?: Intl.DateTimeFormatOptions): string => {
      return formatLocaleDate(date, locale, options);
    },
    [locale]
  );

  const convertDigits = useCallback(
    (text: string | number | bigint): string => {
      return convertDigitsRaw(text, locale);
    },
    [locale]
  );

  const parseDigits = useCallback((text: string): string => {
    return parseLocaleDigits(text);
  }, []);

  const isRtl = useMemo(() => isRtlLocale(locale), [locale]);
  const dir = useMemo(() => getLocaleDirection(locale), [locale]);

  const t = useCallback(
    (key: string, ...params: (string | number | bigint)[]): string => {
      try {
        // Pass raw numbers (converting bigint to number) into banana.i18n() so CLDR plural evaluation works accurately
        const normalizedParams = params.map((param) => (typeof param === "bigint" ? Number(param) : param));
        // Numbers passed as parameters are formatted like n(): the locale's own
        // digits and grouping ("12345" reads "১২,৩৪৫" in Bengali). PLURAL needs
        // the raw number, so only the plain $N placeholders outside "PLURAL:$N"
        // are rewritten, and the raw numbers are still passed for the plural
        // rules. To skip grouping (years, IDs), pass a string: convertDigits(year).
        if (normalizedParams.some((p) => typeof p === "number")) {
          const message = banana.getMessage(key);
          if (message && message !== key) {
            const localized = message.replace(/(PLURAL:\s*)?\$(\d+)(?!\d)/g, (all, plural, index) => {
              if (plural) return all;
              const value = normalizedParams[Number(index) - 1];
              return typeof value === "number" ? formatLocaleNumber(value, locale) : all;
            });
            return banana.i18n(localized, ...normalizedParams);
          }
        }
        return banana.i18n(key, ...normalizedParams);
      } catch (err) {
        console.warn(`[i18n] Failed to format message for key "${key}":`, err);
        const raw = banana.getMessage(key);
        return raw || key;
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [banana, locale, loadedVersion]
  );

  const contextValue = useMemo(
    () => ({
      locale,
      setLocale,
      supportedLanguages,
      t,
      formatNumber,
      n: formatNumber,
      formatDate,
      convertDigits,
      parseDigits,
      isRtl,
      dir,
    }),
    [locale, setLocale, t, formatNumber, formatDate, convertDigits, parseDigits, isRtl, dir]
  );

  return <I18nContext.Provider value={contextValue}>{children}</I18nContext.Provider>;
}

export function useI18n() {
  return useContext(I18nContext);
}
