import { NextResponse, type NextRequest } from "next/server";
import { URL_LANG_HEADER } from "@/i18n/server-header";

// The root layout gets no searchParams, so hand ?userlang= / ?uselang= to it
// as a request header (not exposed to the client).
export function proxy(request: NextRequest) {
  const requestHeaders = new Headers(request.headers);
  requestHeaders.delete(URL_LANG_HEADER);
  const lang = request.nextUrl.searchParams.get("userlang") || request.nextUrl.searchParams.get("uselang");
  if (lang) requestHeaders.set(URL_LANG_HEADER, lang.slice(0, 35));
  return NextResponse.next({ request: { headers: requestHeaders } });
}

export const config = {
  matcher: ["/((?!api|auth|_next/static|_next/image|favicon.ico|icons|images|fonts).*)"],
};
