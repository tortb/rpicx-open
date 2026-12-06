import { createInstance, type i18n as I18nInstance } from "i18next";
import { initReactI18next } from "react-i18next";
import LanguageDetector from "i18next-browser-languagedetector";
import { resources } from "./resources";
import { DEFAULT_LOCALE, LOCALE_COOKIE, NAMESPACES, SUPPORTED_LOCALES, normalizeLocale, type Locale } from "./locale";

export * from "./locale";

/**
 * 创建 i18next 实例。刻意用工厂而非模块级单例：服务端在同一进程内跨请求复用模块状态，
 * 单例会让并发请求串语言（把 A 请求的语言渲染给 B 用户）。按组件挂载创建可保证每请求/每次挂载独立。
 * `initial`：服务端（root layout）按 cookie → Accept-Language 判定后下发，保证 SSR 与客户端首帧一致；
 * 未传时由 LanguageDetector 兜底（cookie → navigator）。
 */
export function createI18n(initial?: Locale): I18nInstance {
  const instance = createInstance();
  void instance
    .use(LanguageDetector)
    .use(initReactI18next)
    .init({
      resources,
      supportedLngs: [...SUPPORTED_LOCALES],
      fallbackLng: DEFAULT_LOCALE,
      lng: initial,
      ns: [...NAMESPACES],
      defaultNS: "common",
      fallbackNS: "common",
      interpolation: { escapeValue: false },
      detection: {
        order: ["cookie", "navigator"],
        lookupCookie: LOCALE_COOKIE,
        caches: [],
        convertDetectedLanguage: (lng) => normalizeLocale(lng),
      },
      // 资源已同步打包，无需 Suspense 挂起；也避免未迁移页被 Suspense 边界阻断。
      react: { useSuspense: false },
    });
  return instance;
}

// 供 React 树之外的命令式代码（如 API 错误码翻译）取当前活动实例。
let active: I18nInstance | null = null;

export function setActiveI18n(instance: I18nInstance | null): void {
  active = instance;
}

export function getActiveI18n(): I18nInstance {
  if (!active) active = createI18n();
  return active;
}
