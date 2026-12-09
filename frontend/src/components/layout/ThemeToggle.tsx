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
import { Sun, Moon, Laptop, Check } from "lucide-react";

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

  useEffect(() => setMounted(true), []);

  const triggerClass =
    "inline-flex items-center justify-center h-8 w-8 rounded-md hover:bg-muted transition-colors select-none outline-none focus-visible:ring-2 focus-visible:ring-ring cursor-pointer text-foreground";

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
        <TriggerIcon className="h-4 w-4" aria-hidden="true" />
      </DropdownMenuTrigger>

      <DropdownMenuContent align={isRtl ? "start" : "end"} className="w-56 p-1">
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
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
