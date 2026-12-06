"use client";

import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import type { TFunction } from "i18next";
import { ArrowLeft, ImageIcon, LoaderCircle, Share2, X, Check } from "lucide-react";
import Link from "next/link";
import Image from "next/image";
import { ThemeToggle } from "@/components/theme-toggle";
import { Select, type SelectOption } from "@/components/ui/select";
import { ShareResultPanel } from "@/components/share-result";
import { fetchAlbumAssets, createShare, type ShareInfo } from "@/lib/api";
import type { Asset } from "@/lib/api";
import { mediaUrl } from "@/lib/media";
import { ROUTES } from "@/lib/routes";
import { useToast } from "@/components/admin/Toast";
import { useI18n } from "@/lib/i18n/provider";

const expireOptions = (t: TFunction): SelectOption[] => [
  { value: "", label: t("common:albums.share.expireNever") },
  { value: "24h", label: t("common:albums.share.expire24h") },
  { value: "7d", label: t("common:albums.share.expire7d") },
  { value: "30d", label: t("common:albums.share.expire30d") },
];

export default function AlbumDetailPage() {
  const { t } = useI18n();
  const params = useParams<{ id: string }>();
  const { data, isLoading, error } = useQuery({
    queryKey: ["album-assets", params.id],
    queryFn: () => fetchAlbumAssets(params.id),
    enabled: !!params.id,
  });

  const assets: Asset[] = data ?? [];
  const { success, error: toastError } = useToast();

  // 按资产存储节点解析媒体链接（CDN 优先，回退后端 /media/ 代理）
  const [urls, setUrls] = useState<Record<string, string>>({});
  useEffect(() => {
    let cancelled = false;
    Promise.all((data ?? []).map(async (a) => [a.id, await mediaUrl(a.object_key, a.storage_config_id, a.moderation_status)] as const))
      .then((entries) => { if (!cancelled) setUrls(Object.fromEntries(entries)); })
      .catch(() => {});
    return () => { cancelled = true; };
  }, [data]);

  // 相册分享弹层
  const [shareOpen, setShareOpen] = useState(false);
  const [sharePassword, setSharePassword] = useState("");
  const [shareExpiresIn, setShareExpiresIn] = useState("");
  const [sharing, setSharing] = useState(false);
  const [shareResult, setShareResult] = useState<ShareInfo | null>(null);

  const doShare = async () => {
    if (assets.length === 0) return;
    setSharing(true);
    try {
      const result = await createShare({
        album_id: params.id,
        password: sharePassword.trim() || undefined,
        expires_in: shareExpiresIn || undefined,
      });
      setShareResult(result);
      success(t("common:albums.share.createdToast"));
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setSharing(false);
    }
  };

  if (error) return <div className="flex min-h-screen items-center justify-center text-muted"><p className="text-lg font-medium">{t("common:common.loadFailed")}</p></div>;

  return (
    <main className="min-h-screen animate-page-enter bg-background px-6 py-6 text-foreground sm:px-10 lg:px-16">
      <header className="mx-auto flex max-w-[1280px] items-center justify-between">
        <Link href={ROUTES.albums} className="inline-flex items-center gap-2 text-sm text-muted transition hover:text-foreground"><ArrowLeft size={16} /> {t("common:nav.albums")}</Link>
        <div className="flex items-center gap-2">
          {assets.length > 0 && (
            <button
              type="button"
              onClick={() => { setShareOpen(true); setShareResult(null); }}
              className="inline-flex items-center gap-1.5 rounded-full border border-line bg-surface-raised px-4 py-2 text-sm font-medium text-muted transition hover:text-foreground"
            >
              <Share2 size={15} /> {t("common:viewer.share")}
            </button>
          )}
          <ThemeToggle />
        </div>
      </header>
      <div className="mx-auto max-w-[1280px] pt-10">
        {isLoading ? (
          <div className="grid grid-cols-3 gap-[2px] sm:grid-cols-4 md:grid-cols-5 lg:grid-cols-6" aria-busy="true" aria-label={t("common:albums.detailLoadingAria")}>
            {Array.from({ length: 18 }).map((_, i) => (
              <div key={i} className="skeleton-shimmer aspect-square" />
            ))}
          </div>
        ) :
         assets.length === 0 ? <div className="flex flex-col items-center py-20 gap-3 text-muted"><ImageIcon size={40} strokeWidth={1.3} /><p className="text-sm">{t("common:albums.emptyDetail")}</p><Link href={ROUTES.library} className="rounded-full bg-accent px-4 py-2 text-sm font-medium text-white">{t("common:albums.goAddPhotos")}</Link></div> : (
          <div className="grid grid-cols-3 gap-[2px] sm:grid-cols-4 md:grid-cols-5 lg:grid-cols-6">
            {assets.map((a) => {
              const isHeic = /heic|heif/i.test(a.mime_type);
              const src = isHeic && urls[a.id] ? `${urls[a.id]}.derived/image.webp` : urls[a.id];
              return (
                <Link key={a.id} href={ROUTES.assetDetail(a.id)} className="relative block aspect-square overflow-hidden bg-surface">
                  {a.media_type === "video" ? (
                    src ? (
                      <video src={src} muted playsInline preload="metadata" className="h-full w-full object-cover" />
                    ) : null
                  ) : a.media_type === "live_photo" ? (
                    <div className="flex h-full w-full items-center justify-center bg-surface"><ImageIcon size={20} strokeWidth={1.3} className="text-muted" /></div>
                  ) : (
                    src ? (
                      <Image src={`${src}?w=400`} alt="" fill className="object-cover transition hover:scale-[1.03]" unoptimized sizes="(max-width: 640px) 33vw, 16vw" />
                    ) : null
                  )}
                </Link>
              );
            })}
          </div>
        )}
      </div>

      {/* 分享弹层 */}
      {shareOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="absolute inset-0 bg-black/40" onClick={() => setShareOpen(false)} aria-hidden />
          <div className="relative w-full max-w-md rounded-2xl border border-line bg-surface-raised p-5 shadow-[var(--shadow)]">
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-[15px] font-semibold">{t("common:albums.share.title", { n: assets.length })}</h3>
              <button onClick={() => setShareOpen(false)} className="rounded-lg p-1 text-muted transition hover:text-foreground" aria-label={t("common:albums.share.closeAria")}><X size={16} /></button>
            </div>
            {shareResult ? (
              <div className="space-y-3">
                <ShareResultPanel
                  url={shareResult.share_url ?? `${window.location.origin}/s/${shareResult.token}`}
                  requiresPassword={shareResult.requires_password}
                  expiresAt={shareResult.expires_at}
                />
                <button type="button" onClick={() => setShareOpen(false)} className="w-full rounded-xl border border-line py-2 text-[13px] text-muted transition hover:text-foreground">
                  {t("common:albums.share.done")}
                </button>
              </div>
            ) : (
              <div className="space-y-3">
                <label className="block">
                  <span className="mb-1.5 block text-[12px] text-muted">{t("common:viewer.passwordOptional")}</span>
                  <input
                    type="password"
                    value={sharePassword}
                    onChange={(e) => setSharePassword(e.target.value)}
                    placeholder={t("common:albums.share.passwordPlaceholder")}
                    className="w-full rounded-xl border border-line bg-surface px-3.5 py-2.5 text-sm outline-none transition focus:border-accent"
                  />
                </label>
                <label className="block">
                  <span className="mb-1.5 block text-[12px] text-muted">{t("common:viewer.expiresIn")}</span>
                  <Select
                    value={shareExpiresIn}
                    onChange={setShareExpiresIn}
                    options={expireOptions(t)}
                  />
                </label>
                <p className="text-[11px] text-muted">{t("common:albums.share.snapshotHint")}</p>
                <button
                  type="button"
                  onClick={() => void doShare()}
                  disabled={sharing}
                  className="flex w-full items-center justify-center gap-2 rounded-xl bg-accent py-2.5 text-sm font-semibold text-white transition hover:opacity-90 disabled:opacity-50"
                >
                  {sharing ? <LoaderCircle size={15} className="animate-spin" /> : <Check size={15} />} {t("common:albums.share.create")}
                </button>
              </div>
            )}
          </div>
        </div>
      )}
    </main>
  );
}
