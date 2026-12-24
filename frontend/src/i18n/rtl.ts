/**
 * Right-to-Left (RTL) language detection and configuration for Feather.
 * Standard Wikimedia RTL language codes.
 */

export const RTL_LOCALES = new Set([
  "ar",  // Arabic (العربية)
  "arc", // Aramaic
  "azb", // South Azerbaijani (تۆرکجه)
  "bcc", // Southern Balochi
  "bgn", // Western Balochi
  "bqi", // Bakhtiari
  "ckb", // Central Kurdish (سۆرانی)
  "dv",  // Dhivehi (ދިވެހިބަސް)
  "fa",  // Persian (فارسی)
  "glk", // Gilaki (گیلکی)
  "he",  // Hebrew (עברית)
  "khw", // Khowar
  "ks",  // Kashmiri (کٲشُر)
  "mzn", // Mazanderani (مازرونی)
  "pnb", // Western Punjabi (پنجابی)
  "ps",  // Pashto (پښتو)
  "sd",  // Sindhi (سنڌي)
  "sdh", // Southern Kurdish
  "skr", // Saraiki (سرائیکی)
  "ug",  // Uyghur (ئۇيغۇرچە)
  "ur",  // Urdu (اردو)
  "yi",  // Yiddish (ייִדיש)
]);

/** ISO 15924 codes of right-to-left scripts (lower-case). */
const RTL_SCRIPTS = new Set(["arab", "aran", "hebr", "syrc", "thaa", "nkoo", "adlm", "rohg", "mand", "samr"]);

/**
 * Returns true if the provided locale code is written Right-to-Left.
 */
export function isRtlLocale(locale: string): boolean {
  if (!locale) return false;
  try {
    const intlLoc = new Intl.Locale(locale) as unknown as {
      textInfo?: { direction?: string };
      getTextInfo?: () => { direction?: string };
    };
    const dir = intlLoc.textInfo?.direction || intlLoc.getTextInfo?.()?.direction;
    if (dir === "rtl") return true;
    if (dir === "ltr") return false;
  } catch {
    // Fallback if Intl.Locale or direction property is not supported
  }
  const [base, ...subtags] = locale.toLowerCase().split(/[-_]/);
  // A script subtag decides over the language ("pa-Arab" is RTL, "ks-Deva" is not).
  const script = subtags.find((s) => s.length === 4);
  if (script) return RTL_SCRIPTS.has(script);
  return RTL_LOCALES.has(base);
}

/**
 * Returns 'rtl' or 'ltr' for HTML dir attribute.
 */
export function getLocaleDirection(locale: string): "rtl" | "ltr" {
  return isRtlLocale(locale) ? "rtl" : "ltr";
}
