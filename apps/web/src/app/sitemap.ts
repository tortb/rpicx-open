import type { MetadataRoute } from "next";

// 站点地图只列公开页面；私有区（文件库/项目/设置/管理后台）不进搜索引擎。
// 部署时用 NEXT_PUBLIC_SITE_URL 指定对外域名，未配置时按本地开发地址输出。
const BASE = (process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000").replace(/\/+$/, "");

export default function sitemap(): MetadataRoute.Sitemap {
  const pages: Array<{ path: string; priority: number }> = [
    { path: "/", priority: 1 },
    { path: "/about", priority: 0.6 },
    { path: "/contact", priority: 0.5 },
    { path: "/login", priority: 0.3 },
    { path: "/register", priority: 0.3 },
  ];
  return pages.map((page) => ({
    url: `${BASE}${page.path}`,
    changeFrequency: "weekly" as const,
    priority: page.priority,
  }));
}