// Locale list and resolution, shared by the server (layout) and the client
// (I18nProvider). No "use client": server code imports it.
import rawManifest from "./manifest.generated.json";

export interface SupportedLanguage {
  code: string;
  name: string;
}

export const supportedLanguages: SupportedLanguage[] = rawManifest as SupportedLanguage[];

/**
 * Resolves a given locale string against the generated manifest.
 * Checks exact match first, then base language code (e.g. "bn-BD" -> "bn").
 */
export function resolveLocale(desired: string | null | undefined): string | null {
  if (!desired) return null;
  const clean = desired.trim().toLowerCase();
  if (!clean) return null;

  const exact = supportedLanguages.find((l) => l.code.toLowerCase() === clean);
  if (exact) return exact.code;

  const base = clean.split("-")[0];
  const baseMatch = supportedLanguages.find((l) => l.code.toLowerCase() === base);
  if (baseMatch) return baseMatch.code;

  return null;
}
