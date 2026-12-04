// Carries an explicit ?userlang= / ?uselang= (e.g. from a meta-wiki link)
// through redirects such as the login page, so the visitor keeps the UI
// language they were sent with instead of falling back to a saved or
// browser language.

type Search = string | URLSearchParams | Record<string, string | string[] | undefined> | null | undefined;

export function requestedLang(search?: Search): string {
  if (search === undefined) {
    search = typeof window !== "undefined" ? window.location.search : "";
  }
  if (!search) return "";
  if (typeof search === "string" || search instanceof URLSearchParams) {
    const p = typeof search === "string" ? new URLSearchParams(search) : search;
    return (p.get("userlang") || p.get("uselang") || "").trim();
  }
  const v = search.userlang ?? search.uselang;
  return (Array.isArray(v) ? v[0] : v || "").trim();
}

/** Appends userlang=<lang> to path when a language was requested. */
export function withLang(path: string, lang: string): string {
  if (!lang) return path;
  return `${path}${path.includes("?") ? "&" : "?"}userlang=${encodeURIComponent(lang)}`;
}

/** /login link that returns to returnPath, both keeping the requested language. */
export function loginHref(returnPath: string, search?: Search): string {
  const lang = requestedLang(search);
  return withLang(`/login?returnTo=${encodeURIComponent(withLang(returnPath, lang))}`, lang);
}
