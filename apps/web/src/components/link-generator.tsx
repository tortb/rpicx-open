"use client";

import { useEffect, useState, useCallback } from "react";
import type { TFunction } from "i18next";
import { Check, Copy, Link2 } from "lucide-react";
import { mediaUrl } from "@/lib/media";
import { formatLink, isVideoKey as isVideo, type LinkFormat } from "@/lib/link-format";
import { useI18n } from "@/lib/i18n/provider";

const FORMATS: LinkFormat[] = ["url", "markdown", "markdown_linked", "html", "bbcode"];

/** 格式名多为技术专有名词（URL / Markdown / HTML / BBCode），四语言沿用原写法，只有「可点击」变体需要译文。 */
const TECHNICAL_LABELS: Record<LinkFormat, string> = {
  url: "URL",
  markdown: "Markdown",
  markdown_linked: "Markdown",
  html: "HTML",
  bbcode: "BBCode",
};

const formatLabel = (t: TFunction, key: LinkFormat): string =>
  key === "markdown_linked" ? t("common:links.formatMarkdownLinked") : TECHNICAL_LABELS[key];

function CopyButton({ text }: { text: string }) {
  const { t } = useI18n();
  const [copied, setCopied] = useState(false);
  const handleCopy = useCallback(async () => {
    await navigator.clipboard.writeText(text);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  }, [text]);

  return (
    <button
      onClick={handleCopy}
      className="inline-flex items-center gap-1.5 rounded-lg bg-surface px-3 py-1.5 text-[11px] font-medium text-foreground transition hover:bg-accent hover:text-white"
    >
      {copied ? <Check size={13} /> : <Copy size={13} />}
      {copied ? t("common:common.copied") : t("common:common.copy")}
    </button>
  );
}

export function LinkGeneratorPanel({
  assetKey,
  originalName,
  storageConfigID,
  moderationStatus,
}: {
  assetKey: string;
  originalName: string;
  storageConfigID?: string;
  moderationStatus?: string;
}) {
  const { t } = useI18n();
  const [format, setFormat] = useState<LinkFormat>("url");
  const [mediaUrlValue, setMediaUrlValue] = useState("");
  useEffect(() => {
    let cancelled = false;
    void mediaUrl(assetKey, storageConfigID, moderationStatus).then((url) => { if (!cancelled) setMediaUrlValue(url); });
    return () => { cancelled = true; };
  }, [assetKey, storageConfigID, moderationStatus]);
  const video = isVideo(assetKey);

  return (
    <div className="rounded-2xl border border-line bg-surface-raised p-4">
      <div className="flex items-center gap-2 mb-3">
        <Link2 size={16} className="text-accent" />
        <span className="text-sm font-medium">{t("common:links.panelTitle")}</span>
      </div>
      <div className="flex gap-1.5 mb-3">
        {FORMATS.map((f) => (
          <button
            key={f}
            onClick={() => setFormat(f)}
            className={`rounded-lg px-3 py-1 text-[12px] font-medium transition-colors ${
              format === f
                ? "bg-accent text-white"
                : "bg-surface text-muted hover:text-foreground"
            }`}
          >
            {formatLabel(t, f)}
          </button>
        ))}
      </div>
      <div className="flex items-center gap-2 rounded-xl bg-surface p-3">
        <code className="flex-1 text-[12px] text-foreground break-all select-all">
          {mediaUrlValue ? formatLink(format, mediaUrlValue, originalName, video) : t("common:links.generating")}
        </code>
        {mediaUrlValue && (
          <CopyButton
            text={formatLink(format, mediaUrlValue, originalName, video)}
          />
        )}
      </div>
    </div>
  );
}

export function BatchLinkGenerator({
  assets,
}: {
  assets: { objectKey: string; originalName: string; storageConfigID?: string; moderationStatus?: string }[];
}) {
  const { t } = useI18n();
  const [format, setFormat] = useState<LinkFormat>("markdown");
  const [copied, setCopied] = useState(false);
  const [urls, setUrls] = useState<Record<string, string>>({});

  useEffect(() => {
    let cancelled = false;
    (async () => {
      const entries = await Promise.all(assets.map(async (a) => [a.objectKey, await mediaUrl(a.objectKey, a.storageConfigID, a.moderationStatus)] as const));
      if (!cancelled) setUrls(Object.fromEntries(entries));
    })();
    return () => { cancelled = true; };
  }, [assets]);

  const text = assets
    .map((a) =>
      urls[a.objectKey]
        ? formatLink(format, urls[a.objectKey], a.originalName, isVideo(a.objectKey))
        : ""
    )
    .filter(Boolean)
    .join("\n");

  const handleCopyAll = async () => {
    await navigator.clipboard.writeText(text);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  if (assets.length === 0) return null;

  return (
    <div className="rounded-2xl border border-line bg-surface-raised p-4">
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-2">
          <Link2 size={16} className="text-accent" />
          <span className="text-sm font-medium">{t("common:links.batchExport", { n: assets.length })}</span>
        </div>
        <button
          onClick={handleCopyAll}
          className="inline-flex items-center gap-1.5 rounded-full bg-accent px-4 py-2 text-[12px] font-semibold text-white transition hover:brightness-105"
        >
          {copied ? <Check size={14} /> : <Copy size={14} />}
          {copied ? t("common:common.copied") : t("common:links.copyAll")}
        </button>
      </div>
      <div className="flex gap-1.5 mb-3">
        {FORMATS.map((f) => (
          <button
            key={f}
            onClick={() => setFormat(f)}
            className={`rounded-lg px-3 py-1 text-[12px] font-medium transition-colors ${
              format === f
                ? "bg-accent text-white"
                : "bg-surface text-muted hover:text-foreground"
            }`}
          >
            {formatLabel(t, f)}
          </button>
        ))}
      </div>
      <pre className="max-h-80 overflow-y-auto rounded-xl bg-surface p-3 text-[11px] text-foreground whitespace-pre-wrap select-all">
        {text}
      </pre>
    </div>
  );
}
