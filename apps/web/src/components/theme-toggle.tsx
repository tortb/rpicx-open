"use client";

import { Monitor, Moon, Sun } from "lucide-react";
import { useEffect, useSyncExternalStore } from "react";
import { useI18n } from "@/lib/i18n/provider";
import { Menu } from "@/components/ui/menu";

type ThemePreference = "light" | "dark" | "system";

const THEME_EVENT = "rpicx-theme-change";
function subscribeTheme(callback: () => void) {
  window.addEventListener("storage", callback);
  window.addEventListener(THEME_EVENT, callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener(THEME_EVENT, callback);
  };
}
function getThemeSnapshot(): ThemePreference {
  const saved = window.localStorage.getItem("rpicx-theme");
  return saved === "light" || saved === "dark" || saved === "system" ? saved : "system";
}

export function ThemeToggle() {
  const { t } = useI18n();
  const preference = useSyncExternalStore(subscribeTheme, getThemeSnapshot, () => "system");
  const labelKey: Record<ThemePreference, string> = {
    light: "ui.themeLight",
    dark: "ui.themeDark",
    system: "ui.themeSystem",
  };
  const options: { value: ThemePreference; label: string; icon: typeof Sun }[] = [
    { value: "light", label: t(labelKey.light), icon: Sun },
    { value: "dark", label: t(labelKey.dark), icon: Moon },
    { value: "system", label: t(labelKey.system), icon: Monitor },
  ];

  useEffect(() => {
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    const applyTheme = () => {
      const isDark = preference === "dark" || (preference === "system" && media.matches);
      document.documentElement.dataset.theme = isDark ? "dark" : "light";
      document.documentElement.dataset.themePreference = preference;
    };
    applyTheme();
    if (preference === "system") {
      media.addEventListener("change", applyTheme);
      return () => media.removeEventListener("change", applyTheme);
    }
  }, [preference]);

  function setTheme(next: ThemePreference) {
    window.localStorage.setItem("rpicx-theme", next);
    window.dispatchEvent(new Event(THEME_EVENT));
  }

  const CurrentIcon = options.find((option) => option.value === preference)?.icon ?? Monitor;

  return (
    <Menu
      align="end"
      ariaLabel={t("ui.theme")}
      trigger={
        <button
          className="inline-flex h-11 w-11 items-center justify-center rounded-full border border-line bg-surface-raised text-muted shadow-xs transition hover:text-foreground"
          aria-label={t("ui.theme")}
        >
          <CurrentIcon size={18} strokeWidth={1.8} />
        </button>
      }
      items={options.map(({ value, label, icon: Icon }) => ({
        key: value,
        label,
        icon: <Icon size={16} strokeWidth={1.8} />,
        checked: preference === value,
        onSelect: () => setTheme(value),
      }))}
    />
  );
}
