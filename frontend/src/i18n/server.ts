import { cookies, headers } from "next/headers";
import { resolveLocale } from "./locales";
import { URL_LANG_HEADER } from "./server-header";

/**
 * The visitor's language, in the order I18nProvider uses on the client:
 * ?userlang/?uselang (an unsupported one means English), the saved choice
 * (feather_lang cookie, written together with localStorage), the browser's
 * languages (Accept-Language), English.
 */
export async function getServerLocale(): Promise<string> {
  const h = await headers();
  const urlLang = h.get(URL_LANG_HEADER);
  if (urlLang) return resolveLocale(urlLang) || "en";

  const saved = resolveLocale((await cookies()).get("feather_lang")?.value);
  if (saved) return saved;

  for (const part of (h.get("accept-language") || "").split(",")) {
    const lang = resolveLocale(part.split(";")[0]);
    if (lang) return lang;
  }
  return "en";
}

/** Messages of a resolved locale; English ships in the client bundle. */
export async function getServerMessages(locale: string): Promise<Record<string, string> | null> {
  if (locale === "en" || resolveLocale(locale) !== locale) return null;
  try {
    return (await import(`./${locale}.json`)).default as Record<string, string>;
  } catch {
    return null;
  }
}
