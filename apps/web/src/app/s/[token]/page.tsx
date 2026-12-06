"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { ArrowLeft, ChevronLeft, ChevronRight, Copy, Home, Link2, Lock, RotateCcw, X } from "lucide-react";
import { fetchShare, verifyShare, type PublicAsset, type ShareInfo } from "@/lib/api";
import { API_BASE } from "@/lib/auth";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";
import { PublicLocaleNav } from "@/components/site/public-locale-nav";
import { Button, Skeleton } from "@/components/ui/primitives";

const MEDIA_BASE = API_BASE.replace(/\/api\/v1\/?$/, "");

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

const mediaUrl = (u: string) => `${MEDIA_BASE}${u}`;

export default function SharePage() {
  const params = useParams<{ token: string }>();
  const token = params?.token ?? "";
  const { t, locale } = useI18n();
  const [share, setShare] = useState<ShareInfo | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [password, setPassword] = useState("");
  const [verifying, setVerifying] = useState(false);
  const [lightbox, setLightbox] = useState<number | null>(null);
  const [copied, setCopied] = useState(false);

  // 拉取分享内容：状态只在 await 之后更新（避免 effect 内同步 setState）
  const [reloadKey, setReloadKey] = useState(0);
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const data = await fetchShare(token);
        if (cancelled) return;
        setShare(data);
        setError("");
      } catch {
        if (!cancelled) setError(t("share.notFound"));
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [token, t, reloadKey]);

  // 重试：事件处理器里置 loading 并触发重新拉取
  function retry() {
    setLoading(true);
    setError("");
    setReloadKey((key) => key + 1);
  }

  async function onSubmitPassword(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (verifying || !password.trim()) return;
    setVerifying(true);
    setError("");
    try {
      setShare(await verifyShare(token, password.trim()));
    } catch {
      setError(t("share.wrongPassword"));
    } finally {
      setVerifying(false);
    }
  }

  // 回退：旧响应（asset 顶层字段）→ 归一化为 items 数组
  const items: PublicAsset[] = share?.items?.length
    ? share.items
    : share?.asset
      ? [share.asset]
      : [];
  const unverified = share?.requires_password === true && items.length === 0;
  const isAlbum = share?.kind === "album" || items.length > 1;

  useEffect(() => {
    if (!isAlbum || lightbox === null) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setLightbox(null);
      if (e.key === "ArrowLeft") setLightbox((i) => (i === null ? i : (i - 1 + items.length) % items.length));
      if (e.key === "ArrowRight") setLightbox((i) => (i === null ? i : (i + 1) % items.length));
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [isAlbum, lightbox, items.length]);

  const current = lightbox !== null ? items[lightbox] : null;

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      // 剪贴板不可用（非 HTTPS / 无权限）时静默失败，用户可手动复制地址栏
    }
  }

  const mediaKindLabel = (item?: PublicAsset) =>
    item?.media_type === "video"
      ? t("share.video")
      : item?.media_type === "live_photo"
        ? "Live Photo"
        : t("share.photo");

  return (
    <main className="flex min-h-[100dvh] flex-col bg-background text-foreground" data-testid="share-page">
      <header className="sticky top-0 z-sticky flex items-center justify-between border-b border-line px-4 py-3 glass-thin sm:px-6">
        <Link
          href={ROUTES.home}
          className="inline-flex items-center gap-1.5 text-sm text-muted transition hover:text-foreground"
        >
          <ArrowLeft size={16} /> {t("share.backToSite")}
        </Link>
        {/* Spec 17-6：公开分享页的语言入口（桌面横排 / 移动端顶栏展开区） */}
        <div className="flex items-center gap-2">
          <span className="hidden text-sm font-semibold tracking-tight sm:block">Rpicx</span>
          <PublicLocaleNav />
        </div>
      </header>

      <div className="flex flex-1 flex-col items-center px-4 py-8 pb-[calc(env(safe-area-inset-bottom,0px)+2rem)] sm:px-6 sm:py-12">
        {/* 加载态：骨架屏，避免长内容时的空白等待 */}
        {loading && (
          <div className="w-full max-w-4xl space-y-4" aria-busy="true">
            <p className="text-center text-sm text-muted">{t("share.loading")}</p>
            <div className="flex justify-center">
              <Skeleton className="h-6 w-48" />
            </div>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-4">
              {Array.from({ length: 8 }).map((_, i) => (
                <Skeleton key={i} className="aspect-square w-full rounded-xl" />
              ))}
            </div>
          </div>
        )}

        {/* 错误态：说明 + 重试 + 返回首页 */}
        {!loading && error && !unverified && (
          <div className="card-surface mt-6 w-full max-w-md px-7 py-9 text-center" data-testid="share-error" role="alert">
            <div className="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-error-soft text-error">
              <Link2 size={22} strokeWidth={1.8} />
            </div>
            <h1 className="text-safe text-[17px] font-semibold tracking-tight text-foreground-strong">
              {t("share.cannotOpen")}
            </h1>
            <p className="text-safe mx-auto mt-1.5 max-w-sm text-[13px] leading-relaxed text-muted">{error}</p>
            <div className="mt-6 flex flex-wrap items-center justify-center gap-3">
              <Button variant="secondary" icon={<RotateCcw size={15} />} onClick={() => void retry()}>
                {t("common.retry")}
              </Button>
              <Link href={ROUTES.home}>
                <Button icon={<Home size={15} />}>{t("share.goHome")}</Button>
              </Link>
            </div>
          </div>
        )}

        {/* 密码保护态 */}
        {!loading && unverified && (
          <div className="w-full max-w-[420px]" data-testid="share-password">
            <div className="flex flex-col items-center gap-3 text-center">
              <span className="flex h-12 w-12 items-center justify-center rounded-full bg-accent-soft text-accent">
                <Lock size={20} />
              </span>
              <h1 className="text-safe text-[21px] font-semibold tracking-tight text-foreground-strong">
                {t("share.passwordProtected")}
              </h1>
              <p className="text-safe text-[13px] text-muted">{t("share.passwordHint")}</p>
            </div>
            <form onSubmit={onSubmitPassword} className="mt-8 space-y-4">
              <label className="block">
                <span className="mb-1.5 block text-[12px] font-medium text-muted-strong">{t("share.passwordLabel")}</span>
                <input
                  required
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  className="h-12 w-full rounded-xl border border-line bg-surface-raised px-4 text-foreground outline-none transition focus:border-accent focus:ring-4 focus:ring-accent/15"
                  placeholder={t("share.passwordPlaceholder")}
                />
              </label>
              {error && (
                <p role="alert" className="text-safe rounded-xl bg-error-soft px-4 py-3 text-[13px] text-error">
                  {error}
                </p>
              )}
              <Button type="submit" loading={verifying} className="w-full" size="lg">
                {t("share.unlock")}
              </Button>
            </form>
          </div>
        )}

        {!loading && !error && !unverified && items.length > 0 && (
          <div className="w-full max-w-5xl">
            <div className="mb-6 text-center">
              <h1 className="text-safe text-[19px] font-semibold tracking-tight text-foreground-strong sm:text-[21px]">
                {isAlbum ? t("share.albumTitle", { count: items.length }) : items[0]?.original_name || t("share.photo")}
              </h1>
              <p className="text-safe mt-1 text-[13px] text-muted">
                {isAlbum ? t("share.tapToView") : `${mediaKindLabel(items[0])} · ${formatBytes(items[0]?.size_bytes ?? 0)}`}
                {share?.expires_at
                  ? ` · ${t("share.expiresAt", { date: new Date(share.expires_at).toLocaleString(locale) })}`
                  : ""}
              </p>
            </div>

            {isAlbum ? (
              /* 相册：网格 + 大图 */
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-4">
                {items.map((item, index) => (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => setLightbox(index)}
                    className="group relative aspect-square overflow-hidden rounded-xl border border-line bg-surface transition hover:border-accent focus-visible:ring-2 focus-visible:ring-accent/40"
                  >
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src={mediaUrl(item.media_url ?? "")}
                      alt={item.original_name || ""}
                      className="h-full w-full object-cover transition duration-300 group-hover:scale-[1.03]"
                      loading="lazy"
                    />
                    {item.media_type === "video" && (
                      <span className="absolute bottom-2 right-2 rounded-full bg-black/55 px-2 py-0.5 text-[11px] text-white">
                        {t("share.video")}
                      </span>
                    )}
                  </button>
                ))}
              </div>
            ) : (
              /* 单内容 */
              <div className="flex w-full flex-col items-center gap-5">
                <div className="w-full overflow-hidden rounded-2xl border border-line bg-black shadow-md">
                  {items[0]?.media_type === "video" ? (
                    <video
                      src={mediaUrl(items[0]?.media_url ?? "")}
                      controls
                      playsInline
                      className="mx-auto max-h-[70vh] w-full object-contain"
                    />
                  ) : (
                    /* eslint-disable-next-line @next/next/no-img-element */
                    <img
                      src={mediaUrl(items[0]?.media_url ?? "")}
                      alt={items[0]?.original_name || ""}
                      className="mx-auto max-h-[70vh] w-full object-contain"
                    />
                  )}
                </div>
              </div>
            )}

            <div className="mt-7 flex flex-wrap items-center justify-center gap-3">
              <Link href={ROUTES.home}>
                <Button variant="secondary">{t("share.createOwn")}</Button>
              </Link>
              <Button
                variant={copied ? "primary" : "secondary"}
                icon={<Copy size={15} />}
                onClick={() => void copyLink()}
              >
                {copied ? t("share.copied") : t("share.copyLink")}
              </Button>
            </div>
          </div>
        )}
      </div>

      {/* 大图灯箱 */}
      {current && (
        <div
          className="fixed inset-0 z-modal flex items-center justify-center bg-black/90 backdrop-blur-sm"
          role="dialog"
          aria-modal="true"
        >
          <button
            type="button"
            onClick={() => setLightbox(null)}
            aria-label={t("common.close")}
            className="absolute right-4 top-4 flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white transition hover:bg-white/20"
          >
            <X size={20} />
          </button>
          {items.length > 1 && (
            <>
              <button
                type="button"
                onClick={() => setLightbox((lightbox! - 1 + items.length) % items.length)}
                aria-label={t("share.prev")}
                className="absolute left-2 flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white transition hover:bg-white/20 sm:left-4"
              >
                <ChevronLeft size={22} />
              </button>
              <button
                type="button"
                onClick={() => setLightbox((lightbox! + 1) % items.length)}
                aria-label={t("share.next")}
                className="absolute right-2 flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white transition hover:bg-white/20 sm:right-4"
              >
                <ChevronRight size={22} />
              </button>
            </>
          )}
          {current.media_type === "video" ? (
            <video
              src={mediaUrl(current.media_url ?? "")}
              controls
              autoPlay
              playsInline
              className="max-h-[82vh] max-w-[94vw] rounded-xl object-contain"
            />
          ) : (
            /* eslint-disable-next-line @next/next/no-img-element */
            <img
              src={mediaUrl(current.media_url ?? "")}
              alt={current.original_name || ""}
              className="max-h-[82vh] max-w-[94vw] rounded-xl object-contain"
            />
          )}
          <span className="absolute bottom-[calc(env(safe-area-inset-bottom,0px)+1.25rem)] left-1/2 max-w-[92vw] -translate-x-1/2 truncate text-[13px] text-white/80">
            {(lightbox ?? 0) + 1} / {items.length}
            {current.original_name ? ` · ${current.original_name}` : ""}
          </span>
        </div>
      )}
    </main>
  );
}
