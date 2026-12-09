import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Licensing and open source",
  description:
    "Feather is free software under the GNU GPL v3 or later; content follows Wikimedia's CC BY-SA 4.0 licensing.",
  alternates: { canonical: "/license" },
};

export default function LicenseLayout({ children }: { children: React.ReactNode }) {
  return children;
}
