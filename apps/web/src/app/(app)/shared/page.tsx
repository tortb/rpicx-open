"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Copy, Share2, Trash2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { fetchShares, revokeShare, type ShareLink } from "@/lib/api";
import type { Asset } from "@/lib/api";
import { useMediaUrl } from "@/lib/media";
import Dialog from "@/components/dialog";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

function formatBytes(bytes: number): string {
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

// 分享封面缩略图：媒体链接按资产存储节点解析（CDN 优先，回退后端 /media/ 代理）
function ShareThumb({ asset }: { asset: Asset | null }) {
  const src = useMediaUrl(asset?.object_key, asset?.storage_config_id, asset?.moderation_status);
  if (!asset) return <Share2 size={18} className="text-muted" />;
  if (!src) return <div className="h-full w-full bg-surface-raised" />;
  if (asset.media_type === "video") {
    return <video src={src} muted playsInline preload="metadata" className="h-full w-full object-cover" />;
  }
  // eslint-disable-next-line @next/next/no-img-element
  return <img src={`${src}?w=96`} alt="" className="h-full w-full object-cover" />;
}

export default function SharedPage() {
  const { t, locale } = useI18n();
  const [items, setItems] = useState<ShareLink[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState<string | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<ShareLink | null>(null);
  const [revokeDialogOpen, setRevokeDialogOpen] = useState(false);

  useEffect(() => {
    (async () => {
      setLoading(true);
      setError("");
      try { setItems((await fetchShares()).items); }
      catch (e) { setError(t("common:myShares.loadFailed", { msg: (e as Error).message || t("common:myShares.retryLater") })); }
      finally { setLoading(false); }
    })();
  }, [t]);

  async function handleRevoke(share: ShareLink) {
    try {
      await revokeShare(share.share.id);
      setItems((prev) => prev.filter((item) => item.share.id !== share.share.id));
      setRevokeTarget(null);
      setRevokeDialogOpen(false);
    } catch {
      setError(t("common:myShares.revokeFailed"));
      setRevokeDialogOpen(false);
    }
  }

  async function copyLink(share: ShareLink) {
    // 后端已配置 FRONTEND_BASE_URL 时返回完整 share_url（真实域名），
    // 否则回退到当前页面 origin + 相对路径。
    const url = share.share_url || `${window.location.origin}${share.url}`;
    await navigator.clipboard?.writeText(url);
    setCopied(share.share.id);
    window.setTimeout(() => setCopied(null), 1500);
  }

  return (
    <main className="min-h-screen animate-page-enter bg-background px-6 py-6 text-foreground sm:px-10 lg:px-16">
      <PageHeader
        title={t("common:myShares.title")}
        back={{ href: ROUTES.library, label: t("common:myShares.backLabel") }}
        className="mx-auto mb-0 max-w-[960px]"
      />
      <div className="mx-auto max-w-[960px] pt-10">
        {error && <p role="alert" className="mb-4 rounded-xl bg-error/10 px-4 py-3 text-sm text-error">{error}</p>}

        {loading && (
          <ul className="grid gap-3" aria-busy="true" aria-label={t("common:myShares.loadingAria")}>
            {Array.from({ length: 5 }).map((_, i) => (
              <li key={i} className="flex items-center gap-4 rounded-xl border border-line bg-surface px-4 py-3">
                <div className="skeleton-shimmer h-11 w-11 shrink-0 rounded-lg" />
                <div className="min-w-0 flex-1 space-y-2">
                  <div className="skeleton-shimmer h-3.5 w-1/3 rounded-md" />
                  <div className="skeleton-shimmer h-3 w-1/2 rounded-md" />
                </div>
                <div className="skeleton-shimmer h-8 w-16 shrink-0 rounded-full" />
              </li>
            ))}
          </ul>
        )}

        {!loading && items.length === 0 && (
          <div className="flex flex-col items-center gap-3 py-20 text-muted">
            <Share2 size={40} strokeWidth={1.3} />
            <p className="text-lg font-medium">{t("common:myShares.emptyTitle")}</p>
            <p className="max-w-sm text-center text-sm">{t("common:myShares.emptyDesc")}</p>
            <Link href={ROUTES.library} className="mt-4 rounded-full bg-accent px-5 py-2.5 text-sm font-medium text-white">{t("common:myShares.goPick")}</Link>
          </div>
        )}

        {!loading && items.length > 0 && (
          <ul className="grid gap-3">
            {items.map((item) => (
              <li key={item.share.id} className="flex items-center gap-4 rounded-xl border border-line bg-surface px-4 py-3">
                <div className="relative flex h-11 w-11 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-surface-raised">
                  <ShareThumb asset={item.kind === "album" ? null : item.asset} />
                  {item.kind === "album" && (
                    <span className="absolute bottom-0.5 right-0.5 rounded bg-black/55 px-1 text-[9px] text-white">{item.item_count ?? 0}</span>
                  )}
                </div>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">
                    {item.kind === "album"
                      ? t("common:myShares.albumShare", { n: item.item_count ?? 0 })
                      : item.asset?.original_name || t("common:myShares.deletedAsset")}
                  </p>
                  <p className="mt-0.5 flex flex-wrap items-center gap-x-2 text-xs text-muted">
                    {item.kind === "album" ? (
                      <span>{item.album_name || t("common:myShares.albumFallback")}</span>
                    ) : (
                      <span>{item.asset ? formatBytes(item.asset.size_bytes) : ""}</span>
                    )}
                    {item.requires_password && <span className="rounded-full bg-surface-raised px-2 py-0.5">{t("common:myShares.passwordProtected")}</span>}
                    {item.share.expires_at && <span>{t("common:myShares.expiresAt", { date: new Date(item.share.expires_at).toLocaleDateString(locale) })}</span>}
                    <span>{t("common:myShares.createdOn", { date: new Date(item.share.created_at).toLocaleDateString(locale) })}</span>
                  </p>
                </div>
                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => void copyLink(item)}
                    className="inline-flex items-center gap-1.5 rounded-full bg-surface-raised px-3 py-2 text-xs font-medium transition hover:text-accent"
                  >
                    <Copy size={13} /> {copied === item.share.id ? t("common:common.copied") : t("common:common.copy")}
                  </button>
                  <button
                    type="button"
                    onClick={() => { setRevokeTarget(item); setRevokeDialogOpen(true); }}
                    className="inline-flex h-8 w-8 items-center justify-center rounded-full text-muted transition hover:bg-error/10 hover:text-error"
                    aria-label={t("common:myShares.revoke")}
                  >
                    <Trash2 size={15} />
                  </button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
      {revokeTarget && (
        <Dialog
          open={revokeDialogOpen}
          title={t("common:myShares.revoke")}
          message={t("common:myShares.revokeMessage")}
          onConfirm={() => handleRevoke(revokeTarget)}
          onCancel={() => { setRevokeDialogOpen(false); setRevokeTarget(null); }}
          variant="danger"
          confirmLabel={t("common:myShares.revokeConfirm")}
        />
      )}
    </main>
  );
}
