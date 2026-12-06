/**
 * 站外链接统一协议白名单（前端审查 L1）：站点公示/页脚的联系方式与备案链接
 * 来自后台可配置数据，直插 href 前必须过白名单，防止 `javascript:` 等值
 * 变成存储型 XSS 汇点。正则沿用 footer-bar 的既有约定。
 */
const SAFE_HREF = /^(https?:|mailto:|tel:|\/[^/])/i;
const EMAIL = /^[^\s@<>"'`/\\]+@[^\s@<>"'`/\\]+\.[^\s@<>"'`/\\]+$/;

export function safeHref(value: string | null | undefined, fallback = "#"): string {
  if (!value) return fallback;
  const trimmed = value.trim();
  return SAFE_HREF.test(trimmed) ? trimmed : fallback;
}

export function safeMailto(value: string | null | undefined, fallback = "#"): string {
  if (!value) return fallback;
  const trimmed = value.trim();
  return EMAIL.test(trimmed) ? `mailto:${trimmed}` : fallback;
}

/**
 * OAuth 授权跳转只接受 https 且属于已知提供方的域名（前端审查 L2）：
 * location.assign 对 `javascript:` 是可执行汇点，不能信任服务端返回的任意 URL。
 */
const OAUTH_HOSTS = ["github.com", "accounts.google.com", "open.weixin.qq.com", "graph.qq.com"];

export function safeOAuthURL(value: string | null | undefined): string | null {
  if (!value) return null;
  try {
    const url = new URL(value);
    if (url.protocol !== "https:") return null;
    const host = url.hostname.toLowerCase();
    return OAUTH_HOSTS.includes(host) ? url.toString() : null;
  } catch {
    return null;
  }
}
