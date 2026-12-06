"use client";

import { Check, Globe, Languages } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { useAuth } from "@/lib/auth-context";
import { updateMe } from "@/lib/api";
import {
  LOCALE_LABELS,
  LOCALE_SHORT_LABELS,
  SUPPORTED_LOCALES,
  type Locale,
} from "@/lib/i18n/locale";
import { Menu } from "@/components/ui/menu";

type SwitcherVariant = "icon" | "row" | "chips" | "list";

/**
 * 全局语言切换器。四种形态复用同一套取数与切换逻辑（Spec 10 的 Menu 负责
 * 桌面下拉避让 / 移动端底部面板），不改 URL、不跳路由：
 * - `icon`：圆形 globe 按钮（应用侧栏、顶栏）
 * - `row`：整行条目（侧边栏/设置里的「语言」行）
 * - `chips`：横排四语短标签（公开页桌面导航栏，Spec 17-6）
 * - `list`：内联四语列表（公开页移动端顶栏展开区，Spec 17-6）
 *
 * `testId` 只加在触发控件上，供 e2e 定位入口；`onPicked` 在选定后回调一次
 * （内联形态用它收起展开区）。cookie 持久化（未登录）+ 账号偏好回写（已登录）。
 */
export function LocaleSwitcher({
  variant = "icon",
  className = "",
  testId,
  onPicked,
}: {
  variant?: SwitcherVariant;
  className?: string;
  testId?: string;
  onPicked?: (locale: Locale) => void;
}) {
  const { locale, setLocale, t } = useI18n();
  const { isAuthenticated } = useAuth();

  const choose = (next: Locale) => {
    setLocale(next);
    if (isAuthenticated) {
      // 账号偏好优先级最高；回写失败不阻断本地切换（下次进入按 cookie 呈现）。
      void updateMe({ preferred_language: next }).catch(() => {});
    }
    onPicked?.(next);
  };

  const items = SUPPORTED_LOCALES.map((value) => ({
    key: value,
    label: LOCALE_LABELS[value],
    checked: locale === value,
    onSelect: () => choose(value),
  }));

  if (variant === "chips") {
    return (
      <div
        role="group"
        aria-label={t("ui.language")}
        data-testid={testId}
        className={`inline-flex items-center gap-0.5 rounded-pill border border-line bg-surface-raised p-0.5 ${className}`}
      >
        {SUPPORTED_LOCALES.map((value) => {
          const active = value === locale;
          return (
            <button
              key={value}
              type="button"
              onClick={() => choose(value)}
              aria-pressed={active}
              className={`min-h-9 rounded-pill px-2.5 text-xs font-medium transition-standard ${
                active ? "bg-foreground text-background" : "text-muted hover:text-foreground"
              }`}
            >
              {LOCALE_SHORT_LABELS[value]}
            </button>
          );
        })}
      </div>
    );
  }

  if (variant === "list") {
    return (
      <div
        role="group"
        aria-label={t("ui.language")}
        data-testid={testId}
        className={`flex w-full flex-col gap-0.5 ${className}`}
      >
        {SUPPORTED_LOCALES.map((value) => {
          const active = value === locale;
          return (
            <button
              key={value}
              type="button"
              onClick={() => choose(value)}
              aria-pressed={active}
              className={`flex w-full items-center gap-2 rounded-xl px-3 py-2.5 text-left text-sm font-medium transition-standard ${
                active ? "bg-accent-soft text-foreground" : "text-muted hover:bg-surface-raised hover:text-foreground"
              }`}
            >
              <span className="min-w-0 flex-1 truncate">{LOCALE_LABELS[value]}</span>
              {active && <Check size={15} className="shrink-0 text-accent" />}
            </button>
          );
        })}
      </div>
    );
  }

  if (variant === "row") {
    return (
      <Menu
        align="start"
        ariaLabel={t("ui.language")}
        trigger={
          <button
            data-testid={testId}
            className={`flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-muted transition hover:bg-surface-raised hover:text-foreground ${className}`}
          >
            <Languages size={18} />
            <span className="min-w-0 flex-1 truncate text-left">{t("ui.language")}</span>
            <span className="shrink-0 text-xs opacity-60">{LOCALE_LABELS[locale]}</span>
          </button>
        }
        items={items}
      />
    );
  }

  return (
    <Menu
      align="end"
      ariaLabel={t("ui.language")}
      trigger={
        <button
          aria-label={t("ui.language")}
          data-testid={testId}
          className={`inline-flex h-11 w-11 items-center justify-center rounded-full border border-line bg-surface-raised text-muted shadow-xs transition hover:text-foreground ${className}`}
        >
          <Globe size={18} strokeWidth={1.8} />
        </button>
      }
      items={items}
    />
  );
}
