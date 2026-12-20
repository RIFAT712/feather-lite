import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "Feather – Wikimedia Contest Platform",
    short_name: "Feather",
    description: "High-throughput contest management and judging platform for Wikipedia and Wikimedia projects.",
    start_url: "/",
    display: "standalone",
    background_color: "#f6f5f3",
    theme_color: "#1c1b1a",
    categories: ["utilities", "productivity"],
    icons: [
      {
        src: "/favicon.ico",
        sizes: "any",
        type: "image/x-icon",
      },
    ],
  };
}
