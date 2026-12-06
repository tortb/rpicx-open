// 语言常量与归一化逻辑：不依赖 i18next，可在服务端组件（root layout / middleware）安全导入。
export const LOCALE_COOKIE = "rpicx-locale";
export const SUPPORTED_LOCALES = ["zh-CN", "zh-TW", "en", "fr"] as const;
export type Locale = (typeof SUPPORTED_LOCALES)[number];
export const DEFAULT_LOCALE: Locale = "zh-CN";

// 与 public/locales 下的文件一一对应；新增模块时同步登记。
export const NAMESPACES = ["common", "auth", "settings", "errors", "admin", "projects", "site"] as const;

/** 语言显示名（始终用各语言自身的写法，翻译切换器中保持可读）。 */
export const LOCALE_LABELS: Record<Locale, string> = {
  "zh-CN": "简体中文",
  "zh-TW": "繁體中文（台灣）",
  en: "English",
  fr: "Français",
};

/**
 * 紧凑标签：公开页桌面导航栏的横排入口用（整名并排会撑破窄屏）。
 * 同 LOCALE_LABELS 一样不做翻译——语言名在任何界面语言下都用自己的写法才认得出。
 */
export const LOCALE_SHORT_LABELS: Record<Locale, string> = {
  "zh-CN": "简中",
  "zh-TW": "繁中",
  en: "EN",
  fr: "FR",
};

export function isSupportedLocale(value: unknown): value is Locale {
  return typeof value === "string" && (SUPPORTED_LOCALES as readonly string[]).includes(value);
}

/** 把浏览器/服务端的语言标签归一化到受支持集合（zh-Hans-CN→zh-CN，zh-HK→zh-TW，en-US→en…）。 */
export function normalizeLocale(input?: string | null): Locale {
  if (!input) return DEFAULT_LOCALE;
  const raw = input.trim();
  if (isSupportedLocale(raw)) return raw;
  const lower = raw.toLowerCase();
  if (lower.startsWith("zh")) {
    return /(tw|hk|mo|hant)/.test(lower) ? "zh-TW" : "zh-CN";
  }
  if (lower.startsWith("fr")) return "fr";
  if (lower.startsWith("en")) return "en";
  return DEFAULT_LOCALE;
}

/**
 * 按 Accept-Language 权重挑一个受支持语言（服务端首访无 cookie 时使用）。
 * 解析形如 `zh-CN,zh;q=0.9,en;q=0.8` 的头部，忽略 q=0 的项。
 */
export function pickFromAcceptLanguage(header?: string | null): Locale {
  if (!header) return DEFAULT_LOCALE;
  const ranked = header
    .split(",")
    .map((part) => {
      const [tag, ...params] = part.trim().split(";");
      const q = params
        .map((p) => p.trim())
        .find((p) => p.startsWith("q="))
        ?.slice(2);
      return { tag: tag.trim(), q: q ? Number(q) : 1 };
    })
    .filter((r) => r.tag && r.tag !== "*" && Number.isFinite(r.q) && r.q > 0)
    .sort((a, b) => b.q - a.q);
  for (const { tag } of ranked) {
    const normalized = normalizeLocale(tag);
    if (isSupportedLocale(normalized)) return normalized;
  }
  return DEFAULT_LOCALE;
}

/** 读取 cookie 中的语言（仅客户端）。 */
export function readCookieLocale(): Locale | null {
  if (typeof document === "undefined") return null;
  const value = document.cookie
    .split("; ")
    .find((c) => c.startsWith(`${LOCALE_COOKIE}=`))
    ?.split("=")[1];
  if (!value) return null;
  const decoded = decodeURIComponent(value);
  return isSupportedLocale(decoded) ? decoded : null;
}

/** 写入语言 cookie（未登录用户持久化，同时让服务端 SSR 与客户端一致）。 */
export function writeCookieLocale(locale: Locale): void {
  if (typeof document === "undefined") return;
  document.cookie = `${LOCALE_COOKIE}=${locale};path=/;max-age=31536000;SameSite=Lax`;
}
