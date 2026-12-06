"use client";

import Link from "next/link";
import { LayoutDashboard } from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

export function AuthHeader() {
  const { t } = useI18n();
  const { isAuthenticated, isLoading } = useAuth();

  // Spec 17-6：语言入口由公开页共用的 <PublicLocaleNav> 统一提供（首页顶栏挂载），
  // 这里不再重复渲染切换器，避免同一顶栏出现两个语言控件。

  if (isLoading) {
    return (
      <span className="hidden px-3 py-2 text-sm text-[var(--muted)] sm:block">
        ...
      </span>
    );
  }

  if (isAuthenticated) {
    return (
      <Link
        href={ROUTES.library}
        className="hidden items-center gap-1.5 rounded-full bg-[var(--foreground)] px-4 py-2.5 text-sm font-medium text-[var(--background)] transition hover:opacity-80 sm:inline-flex"
      >
        <LayoutDashboard size={16} />
        {t("auth:console")}
      </Link>
    );
  }

  return (
    <>
      <Link
        href={ROUTES.login}
        className="hidden px-3 py-2 text-sm text-[var(--muted)] transition hover:text-[var(--foreground)] sm:block"
      >
        {t("auth:login")}
      </Link>
      <Link
        href={ROUTES.register}
        className="rounded-full bg-[var(--foreground)] px-4 py-2.5 text-sm font-medium text-[var(--background)] transition hover:opacity-80"
      >
        {t("auth:getStarted")}
      </Link>
    </>
  );
}
