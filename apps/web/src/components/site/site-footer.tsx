"use client";

/**
 * Spec 13 站点页脚：备案号（ICP/公安）、协议链接、联系我们、社交渠道图标与资质公示入口。
 * 数据来自公开接口 /site-info（模块级缓存，避免多处页脚重复请求）；
 * 未配置的内容一律不渲染（不显示占位与「敬请期待」）。
 */
import Link from "next/link";
import { useEffect, useState } from "react";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";
import { safeHref, safeMailto } from "@/lib/safe-href";
import {
  channelShownOn,
  channelVisibleForLocale,
  fetchSiteInfo,
  filingVisibleForHost,
  pickLocalized,
  siteFileURL,
  type SiteInfoPayload,
} from "@/lib/site-info";
import { PlatformIcon } from "@/components/site/contact-card";
import { Dialog } from "@/components/ui/overlay";
import { Button } from "@/components/ui/primitives";

let cachedPayload: Promise<SiteInfoPayload> | null = null;

function loadSiteInfo(): Promise<SiteInfoPayload> {
  if (!cachedPayload) {
    cachedPayload = fetchSiteInfo().catch((err) => {
      cachedPayload = null;
      throw err;
    });
  }
  return cachedPayload;
}

/** 公安机关备案图标样式：本地内联绘制（蓝底盾形），不引外链也不依赖字体。 */
function PoliceBadge() {
  return (
    <svg viewBox="0 0 24 20" aria-hidden className="h-4 w-5 shrink-0" data-testid="police-badge">
      <rect x="0.5" y="0.5" width="23" height="19" rx="2.5" fill="#1C4FA1" />
      <path d="M12 3.5 16 5v4.2c0 2.7-1.7 4.9-4 6.3-2.3-1.4-4-3.6-4-6.3V5l4-1.5z" fill="none" stroke="#fff" strokeWidth="1.1" strokeLinejoin="round" />
      <path d="M10.2 9.2l1.3 1.3 2.4-2.6" fill="none" stroke="#fff" strokeWidth="1.1" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

export function SiteFooter() {
  const { t, locale } = useI18n();
  const [payload, setPayload] = useState<SiteInfoPayload | null>(null);
  const [viewerOpen, setViewerOpen] = useState(false);
  // 备案是否展示取决于当前主机名：SSR 阶段没有 window，取空串；此时 payload 也为空，
  // 备案区块本来就不渲染，因此不会造成首帧水合不一致。
  const [hostname] = useState(() => (typeof window === "undefined" ? "" : window.location.hostname));

  useEffect(() => {
    let active = true;
    loadSiteInfo()
      .then((data) => {
        if (active) setPayload(data);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  const profile = payload?.profile;
  const footerChannels = (payload?.channels ?? []).filter(
    (ch) => channelShownOn(ch, "footer") && channelVisibleForLocale(ch, locale)
  );
  const qualifications = payload?.qualifications ?? [];

  const showFiling = profile ? filingVisibleForHost(profile.hosts, hostname) : false;
  const years =
    profile?.copyright.start_year && profile.copyright.start_year > 0
      ? `${profile.copyright.start_year}-${new Date().getFullYear()}`
      : `${new Date().getFullYear()}`;
  const copyrightText = profile ? profile.copyright.text[locale] || profile.copyright.text["zh-CN"] || "" : "";
  const hasCopyright = Boolean(profile && (profile.copyright.company || copyrightText));
  const formatDate = (value: string) => {
    try {
      return new Intl.DateTimeFormat(locale, { dateStyle: "medium" }).format(new Date(value));
    } catch {
      return value;
    }
  };

  return (
    <div data-testid="site-footer" className="flex flex-col gap-5">
      {footerChannels.length > 0 && (
        <div className="flex flex-col gap-4 md:flex-row md:flex-wrap md:items-start md:justify-between">
          <nav className="flex flex-wrap items-center gap-x-6 gap-y-2" aria-label={t("site:footer.legal")}>
            <Link href={ROUTES.contact} className="inline-flex min-h-11 items-center px-1 text-sm text-muted transition-colors hover:text-foreground" data-testid="footer-contact">
              {t("site:footer.contact")}
            </Link>
          </nav>

          {footerChannels.length > 0 && (
            <div className="flex flex-wrap items-center gap-2">
              {footerChannels.map((channel) => {
                const title = pickLocalized(channel.title_i18n, locale);
                const href =
                  channel.platform === "email" && channel.value
                    ? safeMailto(channel.value, ROUTES.contact)
                    : safeHref(channel.url, ROUTES.contact);
                const external = channel.platform !== "email" && Boolean(channel.url);
                return (
                  <a
                    key={channel.id}
                    href={href}
                    aria-label={title}
                    title={title}
                    data-testid={`footer-channel-${channel.platform}`}
                    {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}
                    className="inline-flex h-11 w-11 items-center justify-center rounded-2xl border border-line bg-surface-raised text-muted transition-colors hover:text-foreground"
                  >
                    <PlatformIcon platform={channel.platform} />
                  </a>
                );
              })}
            </div>
          )}
        </div>
      )}

      {showFiling && profile && (profile.icp.enabled || profile.police.enabled) && (
        <div className="flex flex-col items-center gap-1 text-center text-xs leading-relaxed text-muted">
          {profile.icp.enabled && profile.icp.number ? (
            <a
              href={safeHref(profile.icp.url)}
              target="_blank"
              rel="noopener noreferrer"
              title={t("site:footer.icpTitle")}
              data-testid="footer-icp"
              className="flex min-h-11 w-full items-center justify-center break-all px-1 transition-colors hover:text-foreground"
            >
              {profile.icp.number}
            </a>
          ) : null}
          {profile.police.enabled && profile.police.number ? (
            <a
              href={safeHref(profile.police.url)}
              target="_blank"
              rel="noopener noreferrer"
              title={t("site:footer.policeTitle")}
              data-testid="footer-police"
              className="inline-flex min-h-11 max-w-full flex-wrap items-center justify-center gap-1.5 px-1 transition-colors hover:text-foreground"
            >
              <PoliceBadge />
              <span>{profile.police.number}</span>
            </a>
          ) : null}
        </div>
      )}

      {hasCopyright && profile ? (
        <p className="text-center text-xs text-muted" data-testid="footer-copyright">
          © {years} {profile.copyright.company || ""}
          {copyrightText ? ` · ${copyrightText}` : ""}
        </p>
      ) : null}

      <Dialog
        open={viewerOpen}
        onClose={() => setViewerOpen(false)}
        title={t("site:footer.qualificationTitle")}
        size="lg"
      >
        <div className="flex flex-col gap-6" data-testid="qualifications-viewer">
          {qualifications.map((item) => (
            <figure key={item.id} className="flex flex-col items-center gap-2">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={siteFileURL(item.url)}
                alt={pickLocalized(item.name_i18n, locale)}
                className="max-h-[60vh] w-auto max-w-full rounded-2xl border border-line object-contain"
                data-testid={`qualification-image-${item.id}`}
              />
              <figcaption className="text-center text-sm text-muted">
                <span className="text-foreground">{pickLocalized(item.name_i18n, locale)}</span>
                {item.watermarked_at ? (
                  <span className="ml-2 text-xs">
                    {t("site:footer.qualificationUpdated", { date: formatDate(item.watermarked_at) })}
                  </span>
                ) : null}
              </figcaption>
            </figure>
          ))}
          <div className="flex justify-center">
            <Button variant="secondary" size="sm" onClick={() => setViewerOpen(false)}>
              {t("site:footer.viewerClose")}
            </Button>
          </div>
        </div>
      </Dialog>
    </div>
  );
}
