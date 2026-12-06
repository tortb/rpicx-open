"use client";

import { useCallback, useEffect, useMemo } from "react";
import { I18nextProvider, useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { useAuth } from "@/lib/auth-context";
import {
  DEFAULT_LOCALE,
  NAMESPACES,
  createI18n,
  isSupportedLocale,
  setActiveI18n,
  writeCookieLocale,
  type Locale,
} from "./config";

type I18nApi = {
  locale: Locale;
  setLocale: (locale: Locale) => void;
  t: TFunction;
};

/**
 * 应用级 i18n Provider。
 * `initialLocale` 由 root layout 在服务端按 cookie → Accept-Language 判定后下发，
 * 使 SSR 与客户端首帧语言一致；账号偏好（优先级 1）由 LocaleSync 在资料加载后覆盖。
 */
export function I18nProvider({
  children,
  initialLocale,
}: {
  children: React.ReactNode;
  initialLocale?: Locale;
}) {
  const instance = useMemo(() => createI18n(initialLocale), [initialLocale]);

  useEffect(() => {
    setActiveI18n(instance);
    return () => setActiveI18n(null);
  }, [instance]);

  return (
    <I18nextProvider i18n={instance}>
      <LocaleSync />
      {children}
    </I18nextProvider>
  );
}

/** 同步 <html lang>，并在拿到账号语言偏好时按其切换（优先级 1）。 */
function LocaleSync() {
  const { i18n } = useTranslation();
  const { user } = useAuth();

  useEffect(() => {
    const pref = user?.preferred_language;
    if (pref && isSupportedLocale(pref) && i18n.resolvedLanguage !== pref) {
      writeCookieLocale(pref);
      void i18n.changeLanguage(pref);
    }
  }, [user?.preferred_language, i18n]);

  useEffect(() => {
    document.documentElement.lang = (i18n.resolvedLanguage as string) ?? DEFAULT_LOCALE;
  }, [i18n.resolvedLanguage]);

  return null;
}

/**
 * 组件内取当前语言与翻译函数。`t` 可访问全部 namespace（默认 common），
 * 跨 namespace 用 `t("auth:login")` 形式。
 */
export function useI18n(): I18nApi {
  const { t, i18n } = useTranslation([...NAMESPACES]);
  const resolved = i18n.resolvedLanguage;
  const locale: Locale = isSupportedLocale(resolved) ? resolved : DEFAULT_LOCALE;

  const setLocale = useCallback(
    (next: Locale) => {
      // 未登录仅写 cookie；已登录的账号偏好回写由调用方（LocaleSwitcher）负责。
      writeCookieLocale(next);
      void i18n.changeLanguage(next);
      document.documentElement.lang = next;
    },
    [i18n]
  );

  return { locale, setLocale, t };
}
