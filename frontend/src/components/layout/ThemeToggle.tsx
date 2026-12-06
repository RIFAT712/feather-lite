"use client";

import React, { useState, useEffect } from "react";
import { useTheme } from "next-themes";
import { useI18n } from "@/i18n/I18nContext";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuGroup,
} from "@/components/ui/dropdown-menu";
import { Sun, Moon, Laptop, Check, Palette } from "lucide-react";

// Palette ids match html[data-palette] in globals.css; "d" (Wikimedia) is the default and sets no attribute.
// The inline script in layout.tsx applies the saved choice before first paint.
const PALETTES = [
  { id: "d", key: "feather-palette-wikimedia", swatch: ["#006699", "#339966", "#990000"] },
  { id: "a", key: "feather-palette-paper", swatch: ["#2f5aa8", "#f7f3ea", "#2b2620"] },
  { id: "b", key: "feather-palette-field", swatch: ["#356b4a", "#c0673f", "#f4efe2"] },
] as const;

const MODES = [
  { id: "light", key: "feather-theme-light", Icon: Sun },
  { id: "dark", key: "feather-theme-dark", Icon: Moon },
  { id: "system", key: "feather-theme-system", Icon: Laptop },
] as const;

const itemClass = "flex items-center justify-between gap-2 py-1.5 px-2 cursor-pointer text-sm rounded-md";

export default function ThemeToggle() {
  const { theme, setTheme, resolvedTheme } = useTheme();
  const { t, isRtl } = useI18n();
  const [mounted, setMounted] = useState(false);
  const [palette, setPalette] = useState("d");

  useEffect(() => {
    setMounted(true);
    setPalette(document.documentElement.getAttribute("data-palette") || "d");
  }, []);

  const choosePalette = (id: string) => {
    setPalette(id);
    try {
      if (id === "d") localStorage.removeItem("feather-palette");
      else localStorage.setItem("feather-palette", id);
    } catch {}
    if (id === "d") document.documentElement.removeAttribute("data-palette");
    else document.documentElement.setAttribute("data-palette", id);
  };

  const triggerClass =
    "inline-flex items-center justify-center h-8 w-8 rounded-md border border-border hover:bg-muted transition-colors select-none outline-none focus-visible:ring-2 focus-visible:ring-ring cursor-pointer bg-background text-foreground";

  if (!mounted) {
    return (
      <div className={triggerClass} aria-hidden="true">
        <Sun className="h-4 w-4" />
      </div>
    );
  }

  const TriggerIcon = resolvedTheme === "dark" ? Moon : Sun;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger className={triggerClass} title={t("feather-appearance")} aria-label={t("feather-appearance")}>
        <TriggerIcon className="h-4 w-4" />
      </DropdownMenuTrigger>

      <DropdownMenuContent align={isRtl ? "start" : "end"} className="w-56 p-1">
        <DropdownMenuGroup>
          <DropdownMenuLabel className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground px-2 py-1">
            <Palette className="h-3.5 w-3.5" />
            {t("feather-palette-label")}
          </DropdownMenuLabel>
          {PALETTES.map((p) => (
            <DropdownMenuItem key={p.id} onClick={() => choosePalette(p.id)} className={itemClass}>
              <span className="flex items-center gap-2">
                <span className="flex -space-x-1" aria-hidden="true">
                  {p.swatch.map((c) => (
                    <span key={c} className="h-3.5 w-3.5 rounded-full border border-background" style={{ background: c }} />
                  ))}
                </span>
                <span className={palette === p.id ? "font-semibold" : ""}>{t(p.key)}</span>
              </span>
              {palette === p.id && <Check className="h-4 w-4 text-primary shrink-0" />}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
        <DropdownMenuSeparator className="my-1" />
        <DropdownMenuGroup>
          <DropdownMenuLabel className="text-xs font-medium text-muted-foreground px-2 py-1">
            {t("feather-theme-label")}
          </DropdownMenuLabel>
          {MODES.map(({ id, key, Icon }) => (
            <DropdownMenuItem key={id} onClick={() => setTheme(id)} className={itemClass}>
              <span className="flex items-center gap-2">
                <Icon className="h-4 w-4 text-muted-foreground shrink-0" />
                <span className={theme === id ? "font-semibold" : ""}>{t(key)}</span>
              </span>
              {theme === id && <Check className="h-4 w-4 text-primary shrink-0" />}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
