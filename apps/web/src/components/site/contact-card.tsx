"use client";

/**
 * 联系渠道卡片（Spec 13）：联系我们页与后台「前台预览」共用同一渲染，
 * 保证预览与真实前台一字不差。图标为自绘内联 SVG（不引第三方资产/字体）。
 */
import { useCallback, useState } from "react";
import { ROUTES } from "@/lib/routes";
import { safeHref } from "@/lib/safe-href";
import {
  channelVisibleForLocale,
  mailtoHref,
  pickLocalized,
  siteFileURL,
  splitEmail,
  type ContactChannel,
} from "@/lib/site-info";
import { Dialog } from "@/components/ui/overlay";
import { Button } from "@/components/ui/primitives";
import { useI18n } from "@/lib/i18n/provider";

type Translate = (key: string, opts?: Record<string, unknown>) => string;

export function PlatformIcon({ platform, className }: { platform: string; className?: string }) {
  const cls = className ?? "h-5 w-5";
  const common = { className: cls, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: 1.7, strokeLinecap: "round" as const, strokeLinejoin: "round" as const, "aria-hidden": true };
  switch (platform) {
    case "email":
      return (
        <svg {...common}>
          <rect x="3" y="5" width="18" height="14" rx="2" />
          <path d="m4 7 8 6 8-6" />
        </svg>
      );
    case "telegram":
      return (
        <svg {...common}>
          <path d="M21 4 3 11l5 2 2 6 3-4 5 3z" />
          <path d="m8 13 9-7" />
        </svg>
      );
    case "youtube":
      return (
        <svg {...common}>
          <rect x="3" y="6" width="18" height="12" rx="3" />
          <path d="m11 9.5 4 2.5-4 2.5z" />
        </svg>
      );
    case "x":
      return (
        <svg {...common}>
          <path d="M5 5l14 14M19 5 5 19" />
        </svg>
      );
    case "wechat":
    case "qq":
      return (
        <svg {...common}>
          <path d="M21 12a8 8 0 0 1-8 8 8.6 8.6 0 0 1-3.2-.6L5 21l1.2-3.4A8 8 0 1 1 21 12z" />
        </svg>
      );
    case "bilibili":
      return (
        <svg {...common}>
          <rect x="3" y="7" width="18" height="12" rx="3" />
          <path d="M8 3l2 3M16 3l-2 3" />
        </svg>
      );
    case "qr_only":
      return (
        <svg {...common}>
          <rect x="4" y="4" width="6" height="6" rx="1" />
          <rect x="14" y="4" width="6" height="6" rx="1" />
          <rect x="4" y="14" width="6" height="6" rx="1" />
          <path d="M14 14h3v3h-3zM20 14v3M17 20h3" />
        </svg>
      );
    default:
      return (
        <svg {...common}>
          <path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 1 0-5.7-5.7L11.5 6.8" />
          <path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 1 0 5.7 5.7l1.5-1.5" />
        </svg>
      );
  }
}

interface ContactCardProps {
  channel: ContactChannel;
  locale: string;
  /** 紧凑模式用于页脚/预览栏，不显示说明。 */
  compact?: boolean;
}

export function ContactCard({ channel, locale, compact = false }: ContactCardProps) {
  const { t } = useI18n();
  const [copied, setCopied] = useState<"idle" | "ok" | "fail">("idle");
  const [zoomOpen, setZoomOpen] = useState(false);

  const title = pickLocalized(channel.title_i18n, locale);
  const description = pickLocalized(channel.description_i18n, locale);
  const isEmail = channel.platform === "email";
  // 邮箱防爬：不在 DOM 里放完整明文，点击/展示时由客户端拼装。
  const emailParts = isEmail ? splitEmail(channel.value) : null;
  const emailAddress = emailParts ? `${emailParts.user}@${emailParts.domain}` : "";
  const qrURL = channel.qr_url ? siteFileURL(channel.qr_url) : "";

  const copyValue = isEmail ? emailAddress : channel.value;
  const handleCopy = useCallback(async () => {
    try {
      await navigator.clipboard.writeText(copyValue);
      setCopied("ok");
    } catch {
      setCopied("fail");
    }
    window.setTimeout(() => setCopied("idle"), 2500);
  }, [copyValue]);

  if (!channelVisibleForLocale(channel, locale)) return null;

  return (
    <div
      className="card-surface flex h-full flex-col gap-3 p-5"
      data-testid="contact-card"
      data-platform={channel.platform}
    >
      <div className="flex items-start gap-3">
        <span className="grid h-10 w-10 shrink-0 place-items-center rounded-2xl bg-surface-raised text-foreground">
          <PlatformIcon platform={channel.platform} />
        </span>
        <div className="min-w-0">
          <p className="truncate text-sm font-medium text-foreground">{title}</p>
          {!compact && description ? (
            <p className="mt-1 text-xs leading-relaxed text-muted">{description}</p>
          ) : null}
        </div>
      </div>

      {qrURL ? (
        <button
          type="button"
          onClick={() => setZoomOpen(true)}
          className="mx-auto rounded-2xl border border-line bg-surface p-2 transition hover:border-accent"
          data-testid="contact-qr-img"
          aria-label={t("site:contact.qrZoom")}
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={qrURL} alt={title} className="h-36 w-36 object-contain" loading="lazy" />
        </button>
      ) : null}

      <div className="mt-auto flex flex-wrap items-center gap-2">
        {isEmail ? (
          <>
            <a
              href={mailtoHref(channel.value)}
              data-testid="contact-email-link"
              className="inline-flex h-9 items-center justify-center rounded-pill bg-accent px-4 text-sm font-medium text-on-accent transition-standard hover:opacity-90"
            >
              {t("site:contact.sendEmail")}
            </a>
            <Button variant="secondary" size="sm" onClick={handleCopy} data-testid="contact-copy-btn">
              {t("site:contact.copy")}
            </Button>
            <span
              role="status"
              aria-live="polite"
              className="text-xs text-muted"
              data-testid="contact-copy-status"
            >
              {copied === "ok" ? t("site:contact.copied") : copied === "fail" ? t("site:contact.copyFailed") : ""}
            </span>
          </>
        ) : null}

        {!isEmail && channel.url ? (
          <a
            href={safeHref(channel.url)}
            target="_blank"
            rel="noopener noreferrer"
            data-testid="contact-link"
            className="inline-flex h-9 items-center justify-center rounded-pill bg-accent px-4 text-sm font-medium text-on-accent transition-standard hover:opacity-90"
          >
            {t("site:contact.open")}
          </a>
        ) : null}

        {!isEmail && channel.value ? (
          <>
            <Button variant="secondary" size="sm" onClick={handleCopy} data-testid="contact-copy-btn">
              {t("site:contact.copy")}
            </Button>
            <span role="status" aria-live="polite" className="text-xs text-muted" data-testid="contact-copy-status">
              {copied === "ok" ? t("site:contact.copied") : copied === "fail" ? t("site:contact.copyFailed") : ""}
            </span>
          </>
        ) : null}

        {qrURL ? (
          <Button variant="ghost" size="sm" onClick={() => setZoomOpen(true)} data-testid="contact-qr-zoom">
            {t("site:contact.qrZoom")}
          </Button>
        ) : null}
      </div>

      <Dialog open={zoomOpen} onClose={() => setZoomOpen(false)} title={title}>
        <div className="flex flex-col items-center gap-3">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={qrURL} alt={title} className="max-h-[60vh] w-auto max-w-full object-contain" />
          <Button variant="secondary" size="sm" onClick={() => setZoomOpen(false)}>
            {t("site:contact.close")}
          </Button>
        </div>
      </Dialog>
    </div>
  );
}

/** 供其它入口（页脚等）跳转到联系页。 */
export function contactRouteHref(): string {
  return ROUTES.contact;
}

export { type Translate as SiteTranslate };
