"use client";

import { useEffect } from "react";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";

// SSR 已按后台 Logo 写好 icons（lib/site-branding.ts）；这里只负责「管理员刚改完 Logo、
// 页面还没刷新」时的就地替换，读的是同一个键名 site.logo_url。
export function SiteConfig() {
  useEffect(() => {
    fetch(`${API_BASE}/system-configs`, { cache: "no-store" })
      .then((response) => (response.ok ? response.json() : null))
      .then((data: { items?: { key: string; value: string }[] } | null) => {
        if (!data?.items) return;

        const name = data.items.find((item) => item.key === "site.name")?.value;
        if (name) document.title = name;

        const description = data.items.find((item) => item.key === "site.description")?.value;
        if (description) {
          let meta = document.querySelector('meta[name="description"]');
          if (!meta) {
            meta = document.createElement("meta");
            meta.setAttribute("name", "description");
            document.head.appendChild(meta);
          }
          meta.setAttribute("content", description);
        }

        const logo = data.items.find((item) => item.key === "site.logo_url")?.value?.trim();
        if (logo) setIconLinks(logo);
      })
      .catch(() => undefined);
  }, []);

  return null;
}

function setIconLinks(logo: string) {
  for (const rel of ["icon", "apple-touch-icon"]) {
    let link = document.querySelector<HTMLLinkElement>(`link[rel="${rel}"]`);
    if (!link) {
      link = document.createElement("link");
      link.rel = rel;
      document.head.appendChild(link);
    }
    link.href = logo;
  }
}
