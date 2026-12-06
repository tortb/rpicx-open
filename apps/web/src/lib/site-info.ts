/**
 * Spec 13 公开站点信息（联系我们 / 备案 / 协议 / 资质）的类型与取数。
 *
 * 公开接口不需要登录，因此这里刻意不走 apiFetch（它会触发登录跳转与 401 处理），
 * 与 lib/documents.ts 的 publicGet 同一思路；页面用客户端组件取数，
 * 邮箱明文不会出现在静态 HTML 里（防爬）。
 */

export const SITE_API_BASE =
  process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";

export type LocaleKey = "zh-CN" | "zh-TW" | "en" | "fr";
export const SITE_LOCALES: LocaleKey[] = ["zh-CN", "zh-TW", "en", "fr"];
export const SITE_DEFAULT_LOCALE: LocaleKey = "zh-CN";

export const SHOW_ON = ["contact_page", "footer", "error_pages"] as const;
export type ShowOn = (typeof SHOW_ON)[number];

export interface SiteLinkSection {
  enabled: boolean;
  number: string;
  url: string;
}

export interface SiteCopyright {
  company: string;
  start_year?: number;
  text: Record<string, string>;
}

export interface SiteProfile {
  icp: SiteLinkSection;
  police: SiteLinkSection;
  hosts: string[];
  copyright: SiteCopyright;
}

export interface ContactChannel {
  id: string;
  platform: string;
  value: string;
  url: string;
  qr_url: string;
  show_on: ShowOn[];
  locales: string[];
  title_i18n: Record<string, string>;
  description_i18n: Record<string, string>;
}

export interface PublicLegalDocument {
  slug: string;
  doc_type: string;
  title_i18n: Record<string, string>;
  show_in_footer: boolean;
  show_at_register: boolean;
  sort_order: number;
  current_version: string;
  effective_at?: string;
  available_locales: string[];
}

export interface PublicLegalDocumentDetail extends PublicLegalDocument {
  body_i18n: Record<string, string>;
  default_locale: string;
}

export interface PublicQualification {
  id: string;
  qual_type: string;
  name_i18n: Record<string, string>;
  url: string;
  watermarked_at?: string;
  sort_order: number;
}

export interface SiteInfoPayload {
  profile: SiteProfile;
  channels: ContactChannel[];
  legal_documents: PublicLegalDocument[];
  qualifications: PublicQualification[];
}

interface Envelope<T> {
  code: number;
  message: string;
  data?: T;
}

async function publicGet<T>(path: string): Promise<T> {
  const res = await fetch(`${SITE_API_BASE}${path}`, { cache: "no-store" });
  if (!res.ok) {
    throw new Error(`request failed: ${res.status}`);
  }
  const body = (await res.json()) as Envelope<T>;
  if (!body.data) {
    throw new Error(body.message || "empty response");
  }
  return body.data;
}

export function fetchSiteInfo(): Promise<SiteInfoPayload> {
  return publicGet<SiteInfoPayload>("/site-info");
}

export function fetchLegalDocument(slug: string): Promise<PublicLegalDocumentDetail> {
  return publicGet<PublicLegalDocumentDetail>(`/site-info/legal/${encodeURIComponent(slug)}`);
}

/** 媒体/图片的绝对地址（后端返回相对路径，例如 /api/v1/site-files/<id>）。 */
export function siteFileURL(path: string): string {
  if (!path) return "";
  if (/^https?:\/\//.test(path)) return path;
  const origin = SITE_API_BASE.replace(/\/api\/v1\/?$/, "");
  return `${origin}${path}`;
}

/**
 * 语言回落：当前语言 → 默认语言（zh-CN）→ 空串。
 * 管理员文案为空时由后端用平台预设补齐，这里只处理「该语言有没有」的问题。
 */
export function pickLocalized(
  map: Record<string, string> | undefined,
  locale: string,
  fallback: LocaleKey = SITE_DEFAULT_LOCALE
): string {
  if (!map) return "";
  return map[locale] || map[fallback] || "";
}

/** 渠道是否对当前语言可见：locales 为空 = 所有语言。 */
export function channelVisibleForLocale(channel: ContactChannel, locale: string): boolean {
  if (!channel.locales || channel.locales.length === 0) return true;
  return channel.locales.includes(locale);
}

/** 渠道是否应在指定位置展示（show_on 为空视为联系页）。 */
export function channelShownOn(channel: ContactChannel, placement: ShowOn): boolean {
  if (!channel.show_on || channel.show_on.length === 0) return placement === "contact_page";
  return channel.show_on.includes(placement);
}

/** 备案是否在当前主机名下展示：hosts 为空 = 所有平台域名。 */
export function filingVisibleForHost(hosts: string[] | undefined, hostname: string): boolean {
  if (!hosts || hosts.length === 0) return true;
  const host = hostname.toLowerCase();
  return hosts.some((h) => h.toLowerCase() === host);
}

/** 邮箱拆分（客户端组装，避免静态 HTML 出现完整邮箱明文）。 */
export function splitEmail(value: string): { user: string; domain: string } {
  const at = value.lastIndexOf("@");
  if (at <= 0) return { user: value, domain: "" };
  return { user: value.slice(0, at), domain: value.slice(at + 1) };
}

export function mailtoHref(value: string): string {
  // 邮箱必须通过字符校验后再拼 mailto:，避免后台配置值注入其他协议（前端审查 L1）。
  return /^[^\s@<>"'`/\\]+@[^\s@<>"'`/\\]+\.[^\s@<>"'`/\\]+$/.test(value.trim()) ? `mailto:${value.trim()}` : "#";
}
