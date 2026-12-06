"use client";

import { useState } from "react";
import { QRCodeSVG } from "qrcode.react";
import { Check, Copy } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { Badge } from "@/components/ui/primitives";

/**
 * 分享结果面板：相册分享与单张分享共用（Spec 10「分享入口统一」）。
 * 统一呈现：链接 + 二维码 + 权限徽标 + 有效期徽标 + 一键复制反馈。
 */
export function ShareResultPanel({
  url,
  requiresPassword,
  expiresAt,
  hint,
  tone = "light",
}: {
  url: string;
  requiresPassword?: boolean;
  expiresAt?: string;
  hint?: string;
  /** 深色容器（如查看器底部的「分享与外链」面板）用 dark，保持同一视觉语言。 */
  tone?: "light" | "dark";
}) {
  const { t, locale } = useI18n();
  const [copied, setCopied] = useState(false);
  const dark = tone === "dark";

  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      // 剪贴板不可用时静默失败：URL 可见可手动选中复制
    }
  }

  return (
    <div className="space-y-3" data-testid="share-result">
      <p className={`text-safe text-[13px] ${dark ? "text-white/60" : "text-muted"}`}>
        {hint ?? t("share.createdHint")}
      </p>

      <div
        className={`flex flex-col items-center gap-4 rounded-2xl border p-4 sm:flex-row sm:items-start ${
          dark ? "border-white/10 bg-white/5" : "border-line bg-surface"
        }`}
      >
        {/* 二维码：始终白底，保证暗色模式下可扫 */}
        <div className="shrink-0 rounded-xl bg-white p-2.5 shadow-xs">
          <QRCodeSVG value={url} size={128} marginSize={0} aria-label={t("share.qrAlt")} />
        </div>

        <div className="w-full min-w-0 space-y-2.5">
          <div
            className={`flex items-center gap-2 rounded-xl border px-3 py-2.5 ${
              dark ? "border-white/15 bg-black/25" : "border-line bg-surface-raised"
            }`}
          >
            <span
              className={`text-safe min-w-0 flex-1 truncate font-mono text-[12px] ${dark ? "text-white/85" : "text-foreground"}`}
            >
              {url}
            </span>
            <button
              type="button"
              onClick={() => void copy()}
              aria-label={t("share.copyLink")}
              className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-lg transition ${
                dark ? "bg-white/15 text-white hover:bg-white/25" : "bg-accent text-accent-foreground hover:brightness-110"
              }`}
            >
              {copied ? <Check size={15} /> : <Copy size={15} />}
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            <Badge tone={requiresPassword ? "warning" : "success"}>
              {requiresPassword ? t("share.badgePassword") : t("share.badgePublic")}
            </Badge>
            <Badge tone="neutral">
              {expiresAt
                ? t("share.expiresAt", { date: new Date(expiresAt).toLocaleString(locale) })
                : t("share.badgePermanent")}
            </Badge>
          </div>

          <p className={`text-safe text-[11px] leading-relaxed ${dark ? "text-white/45" : "text-muted"}`}>
            {t("share.qrHint")}
          </p>
        </div>
      </div>
    </div>
  );
}
