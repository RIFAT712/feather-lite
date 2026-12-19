import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  serverExternalPackages: ["harfbuzzjs", "opentype.js"],
  compress: true,
  poweredByHeader: false,
  typescript: {
    // Verified locally via `tsc --noEmit` before commits; skips duplicate build-time typecheck on Toolforge
    ignoreBuildErrors: true,
  },
  async redirects() {
    return [
      {
        source: "/:path*",
        has: [
          {
            type: "host",
            value: "feather-lite.toolforge.org",
          },
        ],
        destination: "https://feather.toolforge.org/:path*",
        permanent: true,
      },
      // These contest pages became tabs of the contest page (?tab=).
      ...[
        ["stats", "stats"],
        ["statistics", "stats"],
        ["chat", "chat"],
        ["jury", "jury"],
        ["settings", "settings"],
      ].map(([from, tab]) => ({
        source: `/contests/:code/${from}`,
        destination: `/contests/:code?tab=${tab}`,
        permanent: true,
      })),
    ];
  },
  async headers() {
    return [
      {
        source: "/icons/:path*",
        headers: [
          {
            key: "Cache-Control",
            value: "public, max-age=31536000, immutable",
          },
        ],
      },
      {
        source: "/favicon.ico",
        headers: [
          {
            key: "Cache-Control",
            value: "public, max-age=31536000, immutable",
          },
        ],
      },
    ];
  },
  async rewrites() {
    return [
      {
        source: "/auth/:path*",
        destination: "http://localhost:8081/auth/:path*",
      },
      {
        source: "/api/:path*",
        destination: "http://localhost:8081/api/:path*",
      },
    ];
  },
};

export default nextConfig;
