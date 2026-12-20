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
  DropdownMenuSub,
  DropdownMenuSubTrigger,
  DropdownMenuSubContent,
} from "@/components/ui/dropdown-menu";
import { Sun, Moon, Laptop, Check } from "lucide-react";

const MODES = [
  { id: "light", key: "feather-theme-light", Icon: Sun },
  { id: "dark", key: "feather-theme-dark", Icon: Moon },
  { id: "system", key: "feather-theme-system", Icon: Laptop },
] as const;

// Colour themes: parameter sets in globals.css ([data-theme="..."] on <html>).
// layout.tsx applies the saved one before first paint.
const PALETTES = ["graphite", "ink", "forest", "plum", "ember", "feather"] as const;
type Palette = (typeof PALETTES)[number];
const PALETTE_KEY = "feather_palette";

const itemClass = "flex items-center justify-between gap-2 py-1.5 px-2 cursor-pointer text-sm rounded-md";

// submenu: render as a submenu of another menu (the review console's ⋯ menu).
export default function ThemeToggle({ submenu = false }: { submenu?: boolean }) {
  const { theme, setTheme, resolvedTheme } = useTheme();
  const { t, isRtl } = useI18n();
  const [mounted, setMounted] = useState(false);
  const [palette, setPaletteState] = useState<Palette>("graphite");

  useEffect(() => {
    setMounted(true);
    const saved = document.documentElement.dataset.theme as Palette | undefined;
    if (saved && PALETTES.includes(saved)) setPaletteState(saved);
  }, []);

  const setPalette = (p: Palette) => {
    setPaletteState(p);
    document.documentElement.dataset.theme = p;
    try { localStorage.setItem(PALETTE_KEY, p); } catch {}
  };

  const triggerClass =
    "inline-flex items-center justify-center h-8 w-8 rounded-md hover:bg-muted transition-colors select-none outline-none focus-visible:ring-2 focus-visible:ring-ring cursor-pointer text-foreground";

  if (!mounted && !submenu) {
    return (
      <div className={triggerClass} aria-hidden="true">
        <Sun className="h-4 w-4" />
      </div>
    );
  }

  const TriggerIcon = resolvedTheme === "dark" ? Moon : Sun;
  const items = (
    <>
        <DropdownMenuGroup>
          <DropdownMenuLabel className="text-xs font-medium text-muted-foreground px-2 py-1">
            {t("feather-theme-label")}
          </DropdownMenuLabel>
          {MODES.map(({ id, key, Icon }) => (
            <DropdownMenuItem key={id} onClick={() => setTheme(id)} className={itemClass}>
              <span className="flex items-center gap-2">
                <Icon className="h-4 w-4 text-muted-foreground shrink-0" aria-hidden="true" />
                <span className={theme === id ? "font-semibold" : ""}>{t(key)}</span>
              </span>
              {theme === id && <Check className="h-4 w-4 text-primary shrink-0" aria-hidden="true" />}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          <DropdownMenuLabel className="text-xs font-medium text-muted-foreground px-2 py-1">
            {t("feather-theme-palette-label")}
          </DropdownMenuLabel>
          {PALETTES.map((p) => (
            <DropdownMenuItem key={p} onClick={() => setPalette(p)} className={itemClass}>
              <span className="flex items-center gap-2">
                <span data-theme={p} className="theme-swatch size-4 rounded-full shrink-0" aria-hidden="true" />
                <span className={palette === p ? "font-semibold" : ""}>{t(`feather-theme-palette-${p}`)}</span>
              </span>
              {palette === p && <Check className="h-4 w-4 text-primary shrink-0" aria-hidden="true" />}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
    </>
  );

  if (submenu) {
    return (
      <DropdownMenuSub>
        <DropdownMenuSubTrigger>
          <TriggerIcon className="h-4 w-4" aria-hidden="true" />
          {t("feather-appearance")}
        </DropdownMenuSubTrigger>
        <DropdownMenuSubContent className="w-56 p-1">{items}</DropdownMenuSubContent>
      </DropdownMenuSub>
    );
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger className={triggerClass} title={t("feather-appearance")} aria-label={t("feather-appearance")}>
        <TriggerIcon className="h-4 w-4" aria-hidden="true" />
      </DropdownMenuTrigger>

      <DropdownMenuContent align={isRtl ? "start" : "end"} className="w-56 p-1">
        {items}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
