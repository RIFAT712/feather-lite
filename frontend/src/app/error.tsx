"use client";

import { useEffect } from "react";
import Link from "next/link";
import { AlertTriangle, RefreshCw, Home } from "lucide-react";
import { Button, buttonVariants } from "@/components/ui/button";
import { useI18n } from "@/i18n/I18nContext";

export default function ErrorBoundary({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const { t } = useI18n();
  useEffect(() => {
    console.error("[Feather ErrorBoundary]:", error);
  }, [error]);

  return (
    <div className="flex min-h-[60vh] items-center justify-center px-4 py-12">
      <div className="w-full max-w-md overflow-hidden rounded-xl bg-card text-center ring-1 ring-border/70 shadow-md">
        <div className="space-y-4 px-6 pb-6 pt-8">
          <span className="mx-auto flex size-12 items-center justify-center rounded-full bg-destructive/10 text-destructive ring-1 ring-destructive/20">
            <AlertTriangle className="size-6" aria-hidden="true" />
          </span>
          <h1 className="text-lg font-semibold tracking-tight text-foreground">{t("feather-error-title")}</h1>
          <p className="text-sm leading-relaxed text-muted-foreground text-pretty">{t("feather-error-desc")}</p>
          {error?.digest && (
            <p className="inline-block rounded-md bg-muted px-2 py-1 text-xs tabular-nums text-muted-foreground inset-shadow-well">
              {t("feather-error-digest", error.digest)}
            </p>
          )}
        </div>
        <div className="flex flex-wrap items-center justify-center gap-2 border-t border-border/70 bg-muted/30 px-6 py-4">
          <Button type="button" size="sm" onClick={() => reset()} className="gap-2">
            <RefreshCw className="size-3.5" aria-hidden="true" />
            {t("feather-home-retry")}
          </Button>
          <Link href="/" className={buttonVariants({ variant: "outline", size: "sm", className: "gap-2" })}>
            <Home className="size-3.5" aria-hidden="true" />
            {t("feather-nav-home")}
          </Link>
        </div>
      </div>
    </div>
  );
}
