import type { Metadata } from "next";
import { cookies, headers } from "next/headers";
import "./globals.css";
import { Providers } from "@/components/providers";
import { SiteConfig } from "@/components/site-config";
import { DvhProvider } from "@/components/dvh-provider";
import { LOCALE_COOKIE, pickFromAcceptLanguage, isSupportedLocale, DEFAULT_LOCALE } from "@/lib/i18n/locale";
import { resources } from "@/lib/i18n/resources";
import { brandingMetadata, fetchSiteBranding } from "@/lib/site-branding";

export async function generateMetadata(): Promise<Metadata> {
  // Spec 17-10：标签页图标与站点 Logo 同源，SSR 就把 icons 写进 HTML，
  // 不依赖客户端挂载后再补（旧实现读的键名不在后端公开白名单里，Logo 换了图标也不动）。
  const branding = await fetchSiteBranding();
  return {
    title: branding.name || "rpicx-open · 你的媒体图书馆",
    description: "优雅的媒体资产管理与外链服务。",
    ...brandingMetadata(branding),
  };
}

// 服务端判定语言：cookie → Accept-Language，下发给客户端使 SSR 与首帧一致。
async function resolveLocale() {
  const cookieLocale = (await cookies()).get(LOCALE_COOKIE)?.value;
  if (cookieLocale && isSupportedLocale(cookieLocale)) return cookieLocale;
  return pickFromAcceptLanguage((await headers()).get("accept-language")) ?? DEFAULT_LOCALE;
}

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  const locale = await resolveLocale();
  // S-29：生产 CSP 不再放行 'unsafe-inline'，主题引导脚本必须声明 per-request nonce
  // （由 middleware 经 x-nonce 头下发，同一 nonce 也在响应头 CSP 中）。
  const nonce = (await headers()).get("x-nonce") || undefined;
  // 跳过链接在 root layout（RSC）里，取不到 useI18n()；直接用已判定好的 locale 查静态资源，
  // 与 <html lang={locale}> 同源，不会出现首帧与客户端不一致。
  const skipToContent = resources[locale].common.ui.skipToContent;
  return (
    <html lang={locale} suppressHydrationWarning>
      <head>
        <script
          nonce={nonce}
          dangerouslySetInnerHTML={{
            __html: `(() => {
  const saved = localStorage.getItem('rpicx-theme') || 'system';
  const dark = saved === 'dark' || (saved === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  document.documentElement.dataset.themePreference = saved;
})();`,
          }}
        />
      </head>
      <body>
        <a href="#main-content" className="skip-link">{skipToContent}</a>
        <Providers initialLocale={locale}>
          <DvhProvider>
            <SiteConfig />
            <div id="main-content">{children}</div>
          </DvhProvider>
        </Providers>
      </body>
    </html>
  );
}
