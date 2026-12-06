"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { SiteFooter } from "@/components/site/site-footer";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";

interface FooterLink {
  label: string;
  href: string;
}

export function FooterBar() {
  const [links, setLinks] = useState<FooterLink[]>([]);
  const [footerText, setFooterText] = useState("");

  useEffect(() => {
    fetch(`${API_BASE}/system-configs`, { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then((data: { items?: { key: string; value: string }[] } | null) => {
        if (!data?.items) return;
        const rawLinks = data.items.find((i) => i.key === "site.footer_links")?.value;
        const rawText = data.items.find((i) => i.key === "site.footer_text")?.value;

        if (rawLinks) {
          try {
            const parsed = JSON.parse(rawLinks);
            if (Array.isArray(parsed)) setLinks(parsed);
          } catch {
            // 无效 JSON，忽略
          }
        }
        if (rawText) setFooterText(rawText);
      })
      .catch(() => {});
  }, []);

  // 即使未配置 site.footer_text/links，也要渲染 Spec 13 的站点页脚（备案/协议/联系）。
  return (
    <footer className="border-t border-line bg-surface">
      <div className="mx-auto flex max-w-6xl flex-col gap-6 px-6 py-8 sm:px-10">
        {(links.length > 0 || footerText) && (
          <div>
            {links.length > 0 && (
              <nav className="flex flex-wrap justify-center gap-x-8 gap-y-3 md:justify-start">
                {links.map((link) => (
                  <Link
                    key={link.href}
                    href={/^(https?:|mailto:|tel:|\/[^/])/i.test(link.href) ? link.href : "#"}
                    className="text-sm text-muted transition-colors hover:text-foreground"
                  >
                    {link.label}
                  </Link>
                ))}
              </nav>
            )}
            {footerText && (
              <p className={`text-[13px] text-muted ${links.length > 0 ? "mt-4" : ""} text-center md:text-left`}>
                {footerText}
              </p>
            )}
          </div>
        )}
        <SiteFooter />
      </div>
    </footer>
  );
}
