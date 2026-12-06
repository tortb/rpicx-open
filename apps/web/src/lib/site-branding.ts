/**
 * Spec 17-10：站点品牌（名称 / Logo）来自后台 system-configs，标签页图标必须与它同源。
 *
 * 之前只有客户端组件在挂载后改 <link rel="icon">，而且读的键名（site.favicon）
 * 根本不在后端公开白名单里，所以「后台换了 Logo，标签页图标不变」。
 * 这里把取数收到服务端，SSR 直接把 icons 写进 HTML，客户端只做无需刷新时的替换。
 */
import type { Metadata } from "next";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";

interface ConfigItem {
  key: string;
  value: string;
  updated_at?: string;
}

export interface SiteBranding {
  name: string;
  logoUrl: string;
  revision: string;
}

const EMPTY_BRANDING: SiteBranding = { name: "", logoUrl: "", revision: "" };

export async function fetchSiteBranding(): Promise<SiteBranding> {
  try {
    const res = await fetch(`${API_BASE}/system-configs`, { next: { revalidate: 60 } });
    if (!res.ok) return EMPTY_BRANDING;
    const body = (await res.json()) as { items?: ConfigItem[] };
    const items = body.items ?? [];
    const find = (key: string) => items.find((item) => item.key === key);
    const logo = find("site.logo_url")?.value?.trim() ?? "";
    if (!logo) return { ...EMPTY_BRANDING, name: find("site.name")?.value?.trim() ?? "" };
    return {
      name: find("site.name")?.value?.trim() ?? "",
      logoUrl: absoluteURL(logo),
      revision: revisionOf(find("site.logo_url")?.updated_at, logo),
    };
  } catch {
    // 后端没起来 / 配置为空时不能拖垮整站渲染，退回仓库自带的静态图标。
    return EMPTY_BRANDING;
  }
}

function absoluteURL(value: string): string {
  if (/^https?:\/\//i.test(value)) return value;
  const origin = API_BASE.replace(/\/api\/v1\/?$/, "");
  return `${origin}${value.startsWith("/") ? value : `/${value}`}`;
}

/** 缓存失效靠 URL 上的版本号：换 Logo（路径变）或改 Logo（updated_at 变）都会刷新。 */
function revisionOf(updatedAt: string | undefined, fallbackSource: string): string {
  const parsed = updatedAt ? Date.parse(updatedAt) : NaN;
  if (Number.isFinite(parsed)) return parsed.toString(36);
  let hash = 0;
  for (let i = 0; i < fallbackSource.length; i += 1) {
    hash = (hash * 31 + fallbackSource.charCodeAt(i)) | 0;
  }
  return Math.abs(hash).toString(36);
}

function busted(url: string, revision: string): string {
  const sep = url.includes("?") ? "&" : "?";
  return `${url}${sep}v=${revision}`;
}

function mimeOf(url: string): string | undefined {
  if (/\.svg($|\?)/i.test(url)) return "image/svg+xml";
  if (/\.png($|\?)/i.test(url)) return "image/png";
  if (/\.jpe?g($|\?)/i.test(url)) return "image/jpeg";
  if (/\.ico($|\?)/i.test(url)) return "image/x-icon";
  return undefined;
}

/** 后台没配 Logo 时的兜底：Next 自身的 src/app/favicon.ico 仍然生效，只需补 apple-touch-icon。 */
export function brandingMetadata(branding: SiteBranding): Pick<Metadata, "icons"> {
  if (!branding.logoUrl) {
    return { icons: { icon: "/favicon.ico", apple: "/logo.png" } };
  }
  const url = busted(branding.logoUrl, branding.revision);
  const type = mimeOf(url);
  return {
    icons: {
      icon: [{ url, ...(type ? { type } : {}) }],
      shortcut: [{ url, ...(type ? { type } : {}) }],
      apple: [{ url, sizes: "180x180", ...(type ? { type } : {}) }],
    },
  };
}

export function brandingIcons(branding: SiteBranding): MetadataRouteManifestIcons {
  if (!branding.logoUrl) {
    return [
      { src: "/logo.png", sizes: "512x512", type: "image/png" },
      { src: "/favicon.ico", sizes: "any", type: "image/x-icon" },
    ];
  }
  const url = busted(branding.logoUrl, branding.revision);
  return [
    { src: url, sizes: "192x192", type: mimeOf(url) ?? "image/png" },
    { src: url, sizes: "512x512", type: mimeOf(url) ?? "image/png" },
    { src: url, sizes: "any", type: "image/svg+xml", purpose: "maskable" },
  ];
}

type MetadataRouteManifestIcons = NonNullable<import("next").MetadataRoute.Manifest["icons"]>;
