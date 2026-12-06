"use client";

import { useState, useEffect, useRef, useCallback } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, ChevronLeft, ChevronRight, Download, Info, Link2, LoaderCircle, Play, ShieldAlert, Trash2, X, ZoomIn, ZoomOut } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import Image from "next/image";
import Hls from "hls.js";
import type { Asset, AssetDetail, ShareInfo } from "@/lib/api";
import { createShare, deleteAsset, fetchAssetDetail } from "@/lib/api";
import { ROUTES } from "@/lib/routes";
import Dialog from "@/components/dialog";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { LinkGeneratorPanel } from "./link-generator";
import { ShareResultPanel } from "./share-result";
import { useMediaUrl } from "@/lib/media";
import { useDevice } from "@/lib/device";
import { storageSourceLabel } from "@/lib/storage-source";
import { useI18n } from "@/lib/i18n/provider";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";
const API_ORIGIN = API_BASE.replace(/\/api\/v1\/?$/, "");
const MEDIA_ORIGIN = API_ORIGIN;

// 分享 / 外链生成面板：直接媒体外链 + 分享链接（可加密码/有效期）。
function ShareSheet({ asset, open, onClose }: { asset: Asset; open: boolean; onClose: () => void }) {
  const { t } = useI18n();
  const [password, setPassword] = useState("");
  const [expiresIn, setExpiresIn] = useState("7d");
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<ShareInfo | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    document.body.style.overflow = open ? "hidden" : "";
    return () => { document.body.style.overflow = ""; };
  }, [open]);

  async function handleCreate() {
    if (creating) return;
    setCreating(true);
    setError("");
    setCreated(null);
    try {
      const result = await createShare({
        asset_id: asset.id,
        password: password.trim() || undefined,
        expires_in: expiresIn || undefined,
      });
      setCreated(result);
    } catch (e) {
      setError(e instanceof Error ? e.message : t("common:viewer.createShareFailed"));
    } finally {
      setCreating(false);
    }
  }

  return (
    <>
      {open && <div className="fixed inset-0 z-50 bg-black/50 backdrop-blur-md" onClick={onClose} />}
      <div className={`fixed bottom-0 left-0 right-0 z-50 mx-auto max-w-[560px] rounded-t-3xl bg-[#1c1c1e] shadow-2xl transition-transform duration-300 ${open ? "translate-y-0" : "translate-y-full"}`}>
        <div className="flex items-center justify-between px-6 py-5">
          <h2 className="text-[17px] font-semibold text-white">{t("common:viewer.shareSheetTitle")}</h2>
          <button onClick={onClose} className="rounded-full p-2 text-white/60 transition hover:bg-white/10 hover:text-white" aria-label={t("common:viewer.shareSheetCloseAria")}><X size={18} /></button>
        </div>
        <div className="max-h-[70vh] space-y-6 overflow-y-auto px-6 pb-8">
          {/* 分享链接 */}
          <section>
            <h3 className="mb-3 text-sm font-medium text-white/80">{t("common:viewer.shareLinks")}</h3>
            <div className="space-y-3 rounded-2xl bg-white/5 p-4">
              <label className="block">
                <span className="mb-1.5 block text-xs text-white/50">{t("common:viewer.passwordOptional")}</span>
                <input
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder={t("common:viewer.passwordPlaceholder")}
                  className="h-10 w-full rounded-xl bg-black/25 px-3 text-sm text-white outline-none ring-1 ring-white/15 transition placeholder:text-white/40 focus:ring-2 focus:ring-white/40"
                />
              </label>
              <label className="block">
                <span className="mb-1.5 block text-xs text-white/50">{t("common:viewer.expiresIn")}</span>
                <select
                  value={expiresIn}
                  onChange={(e) => setExpiresIn(e.target.value)}
                  className="h-10 w-full rounded-xl border border-white/15 bg-black/25 px-3 text-sm text-white outline-none transition focus:border-white/40 focus:ring-4 focus:ring-white/15"
                >
                  <option value="">{t("common:viewer.expiresNever")}</option>
                  <option value="24h">{t("common:viewer.expires24h")}</option>
                  <option value="7d">{t("common:viewer.expires7d")}</option>
                  <option value="30d">{t("common:viewer.expires30d")}</option>
                </select>
              </label>
              {error && <p className="rounded-xl bg-red-500/10 px-3 py-2 text-sm text-red-400">{error}</p>}
              {created ? (
                <ShareResultPanel
                  tone="dark"
                  url={created.share_url || `${window.location.origin}/s/${created.token}`}
                  requiresPassword={created.requires_password}
                  expiresAt={created.expires_at}
                />
              ) : (
                <button
                  onClick={() => void handleCreate()}
                  disabled={creating}
                  className="flex h-10 w-full items-center justify-center gap-2 rounded-full bg-white text-sm font-semibold text-black transition hover:bg-white/85 disabled:cursor-wait disabled:opacity-60"
                >
                  {creating && <LoaderCircle size={15} className="animate-spin" />}{t("common:viewer.createShareLink")}
                </button>
              )}
            </div>
          </section>

          {/* 直接外链：LinkGeneratorPanel 使用主题色（浅色主题白底深色文字），
              不可用父级 [&_code]:text-white 之类的强制覆盖，否则浅色主题下
              会出现白字白底导致内容不可读。 */}
          <section>
            <h3 className="mb-3 text-sm font-medium text-white/80">{t("common:viewer.directLink")}</h3>
            <LinkGeneratorPanel assetKey={asset.object_key} originalName={asset.original_name} storageConfigID={asset.storage_config_id} moderationStatus={asset.moderation_status} />
          </section>
        </div>
      </div>
    </>
  );
}

function EXIFSheet({ asset, metadata, open, onClose }: {
  asset: Asset; metadata?: Record<string, unknown>; open: boolean; onClose: () => void;
}) {
  const { t, locale } = useI18n();
  useEffect(() => {
    document.body.style.overflow = open ? "hidden" : "";
    return () => { document.body.style.overflow = ""; };
  }, [open]);

  const num = (v: unknown) => (typeof v === "number" ? v : undefined);
  const str = (v: unknown) => (typeof v === "string" && v ? v : undefined);

  const items: [string, string][] = [
    [t("common:viewer.fileName"), asset.original_name],
    [t("common:viewer.fileType"), asset.mime_type],
    [t("common:viewer.fileSize"), asset.size_bytes > 1_048_576 ? `${(asset.size_bytes / 1_048_576).toFixed(1)} MB` : `${(asset.size_bytes / 1024).toFixed(0)} KB`],
    ...(num(metadata?.width) && num(metadata?.height) ? [[`${metadata?.width} × ${metadata?.height} px`, t("common:viewer.resolution")]] as [string, string][] : []),
    ...(num(metadata?.duration_ms) && metadata?.duration_ms ? [[t("common:viewer.duration"), t("common:viewer.durationValue", { value: ((metadata?.duration_ms as number) / 1000).toFixed(1) })]] as [string, string][] : []),
    ...(str(metadata?.camera_make) || str(metadata?.camera_model) ? [[t("common:viewer.camera"), `${str(metadata?.camera_make) ?? ""} ${str(metadata?.camera_model) ?? ""}`.trim()]] as [string, string][] : []),
    ...(num(metadata?.iso) && metadata?.iso ? [["ISO", String(metadata?.iso)]] as [string, string][] : []),
    ...(str(metadata?.focal_length) ? [[t("common:viewer.focalLength"), metadata?.focal_length as string]] as [string, string][] : []),
    ...(str(metadata?.shutter_speed) ? [[t("common:viewer.shutter"), metadata?.shutter_speed as string]] as [string, string][] : []),
    ...(num(metadata?.latitude) && num(metadata?.longitude) ? [[t("common:viewer.location"), `${(metadata?.latitude as number).toFixed(5)}, ${(metadata?.longitude as number).toFixed(5)}`]] as [string, string][] : []),
    [t("common:viewer.uploadedAt"), new Date(asset.created_at).toLocaleString(locale)],
    ...(asset.storage ? [[t("common:viewer.storageSource"), storageSourceLabel(asset.storage)] as [string, string]] : []),
    [
      t("common:viewer.status"),
      asset.moderation_status === "blocked"
        ? t("common:viewer.moderationBlocked")
        : asset.moderation_status === "pending-review"
          ? t("common:viewer.moderationPending")
          : asset.status === "pending"
            ? t("common:viewer.processing")
            : asset.status === "active"
              ? t("common:viewer.statusNormal")
              : asset.status,
    ],
  ];

  return (
    <>
      {open && <div className="fixed inset-0 z-50 bg-black/50 backdrop-blur-md transition-opacity" onClick={onClose} />}
      <div className={`fixed inset-y-0 right-0 z-50 w-[360px] max-w-[92vw] bg-[#1c1c1e] shadow-2xl transition-transform duration-350 ease-out ${open ? "translate-x-0" : "translate-x-full"}`}>
        <div className="flex items-center justify-between px-6 py-5">
          <h2 className="text-[17px] font-semibold text-white">{t("common:viewer.infoTitle")}</h2>
          <button onClick={onClose} className="rounded-full p-2 text-white/60 transition hover:bg-white/10 hover:text-white" aria-label={t("common:viewer.infoCloseAria")}><X size={18} /></button>
        </div>
        <div className="px-6 pb-8">
          {asset.media_type !== "image" && (
            <div className="mb-5 flex items-center gap-2 rounded-xl bg-white/5 px-4 py-3">
              <span className="text-xs font-medium text-white/80">{asset.media_type === "video" ? t("common:ui.typeVideo") : t("common:ui.typeLivePhoto")}</span>
            </div>
          )}
          <dl className="space-y-5">
            {items.map(([label, value]) => (
              <div key={label} className="flex items-baseline justify-between">
                <dt className="text-[13px] text-white/50">{label}</dt>
                <dd className="max-w-[200px] text-right text-[14px] text-white break-all">{value}</dd>
              </div>
            ))}
          </dl>
        </div>
      </div>
    </>
  );
}

// HLS 播放：优先使用浏览器原生支持（Safari），否则用 hls.js，失败时回退原始 MP4。
// worker 尚未转码时 m3u8 不存在，若直接让 hls.js 加载会依赖它的错误回调回退，
// 该行为在不同浏览器（如 Edge）上不可靠导致黑屏；这里先用 HEAD 探测播放列表，
// 不存在则直接播放原始文件，所有浏览器行为一致。
const RATE_KEY = "rpicx-video-rate";
const POS_KEY_PREFIX = "rpicx-video-pos:";
const PLAYBACK_RATES = [0.5, 1, 1.5, 2];
/** 距片头/片尾 3 秒内不记忆进度，避免把「刚打开」当成观看位置。 */
const POS_MARGIN = 3;

function HLSVideo({ hlsUrl, fallbackUrl, className, assetKey }: { hlsUrl?: string; fallbackUrl: string; className?: string; assetKey?: string }) {
  const { t } = useI18n();
  const videoRef = useRef<HTMLVideoElement>(null);
  const [useFallback, setUseFallback] = useState(() => !hlsUrl);
  const [rate, setRate] = useState(1);
  const [ratesOpen, setRatesOpen] = useState(false);

  // 倍速全局记忆 + 观看进度按资产记忆（Spec 10：倍速 / 记忆进度）
  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    const storedRate = Number(window.localStorage.getItem(RATE_KEY) ?? "1");
    const initialRate = PLAYBACK_RATES.includes(storedRate) ? storedRate : 1;
    setRate(initialRate);
    const posKey = assetKey ? `${POS_KEY_PREFIX}${assetKey}` : "";
    const onLoadedMetadata = () => {
      video.playbackRate = initialRate;
      if (!posKey) return;
      const saved = Number(window.localStorage.getItem(posKey) ?? "0");
      if (Number.isFinite(saved) && saved > POS_MARGIN && saved < video.duration - POS_MARGIN) {
        video.currentTime = saved;
      }
    };
    const savePosition = () => {
      if (!posKey || !video.currentTime) return;
      try {
        window.localStorage.setItem(posKey, String(Math.floor(video.currentTime)));
      } catch { /* 隐私模式下 localStorage 不可用，忽略 */ }
    };
    let lastSaved = 0;
    const onTimeUpdate = () => {
      const now = Date.now();
      if (now - lastSaved < 2000) return;
      lastSaved = now;
      savePosition();
    };
    video.addEventListener("loadedmetadata", onLoadedMetadata);
    video.addEventListener("timeupdate", onTimeUpdate);
    return () => {
      video.removeEventListener("loadedmetadata", onLoadedMetadata);
      video.removeEventListener("timeupdate", onTimeUpdate);
      savePosition();
    };
  }, [assetKey]);

  useEffect(() => {
    if (!hlsUrl) return;
    const video = videoRef.current;
    if (!video) return;
    // 原生 HLS 支持（Safari / iOS）
    if (video.canPlayType("application/vnd.apple.mpegurl") !== "") {
      video.src = hlsUrl;
      return;
    }
    if (!Hls.isSupported()) {
      video.src = fallbackUrl;
      return;
    }
    let cancelled = false;
    let hls: Hls | null = null;
    // 探测 m3u8 是否已生成（worker 未转码时 404）
    fetch(hlsUrl, { method: "HEAD" })
      .then((res) => {
        if (cancelled) return;
        if (!res.ok) {
          setUseFallback(true);
          return;
        }
        hls = new Hls();
        hls.loadSource(hlsUrl);
        hls.attachMedia(video);
        hls.on(Hls.Events.ERROR, (_event, data) => {
          if (data.fatal) {
            hls?.destroy();
            hls = null;
            setUseFallback(true);
          }
        });
      })
      .catch(() => { if (!cancelled) setUseFallback(true); });
    return () => { cancelled = true; hls?.destroy(); };
  }, [hlsUrl, fallbackUrl]);

  const chooseRate = (next: number) => {
    setRate(next);
    setRatesOpen(false);
    try { window.localStorage.setItem(RATE_KEY, String(next)); } catch { /* ignore */ }
    if (videoRef.current) videoRef.current.playbackRate = next;
  };

  return (
    <div className="relative inline-flex max-h-full max-w-full items-center justify-center">
      <video ref={videoRef} controls playsInline className={className} src={useFallback ? fallbackUrl : undefined} />
      <div className="absolute right-3 top-3 z-10">
        <button
          type="button"
          onClick={() => setRatesOpen((open) => !open)}
          aria-label={t("common:viewer.playbackRateAria", { rate })}
          aria-haspopup="menu"
          aria-expanded={ratesOpen}
          className="rounded-full bg-black/55 px-3 py-1.5 text-[13px] font-medium text-white backdrop-blur-md transition hover:bg-black/70"
        >
          {rate}x
        </button>
        {ratesOpen && (
          <div role="menu" className="absolute right-0 mt-1.5 w-24 overflow-hidden rounded-2xl border border-white/10 bg-black/80 p-1 backdrop-blur-xl">
            {PLAYBACK_RATES.map((value) => (
              <button
                key={value}
                type="button"
                role="menuitemradio"
                aria-checked={value === rate}
                onClick={() => chooseRate(value)}
                className={`flex w-full items-center justify-between rounded-xl px-3 py-2 text-[13px] transition hover:bg-white/10 ${value === rate ? "text-white" : "text-white/70"}`}
              >
                {value}x
                {value === rate && <span aria-hidden>✓</span>}
              </button>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

// Live Photo：默认显示照片，点击播放叠加的 motion 视频。
function LivePhoto({ imageUrl, motionUrl, name }: { imageUrl: string; motionUrl?: string; name: string }) {
  const { t } = useI18n();
  const [playing, setPlaying] = useState(false);

  if (!motionUrl) {
    return <Image src={imageUrl} alt={name} fill className="object-contain p-8" unoptimized sizes="100vw" priority />;
  }

  return (
    <div className="relative flex max-h-full max-w-full items-center justify-center">
      {playing ? (
        <video
          src={motionUrl}
          autoPlay
          muted
          playsInline
          controls
          onEnded={() => setPlaying(false)}
          className="max-h-full max-w-full rounded-xl shadow-2xl"
        />
      ) : (
        <div className="relative inline-block">
          <Image src={imageUrl} alt={name} fill sizes="100vw" className="!relative max-h-full max-w-full rounded-xl object-contain shadow-2xl" unoptimized priority />
          <button
            type="button"
            onClick={() => setPlaying(true)}
            aria-label={t("common:viewer.playLivePhotoAria")}
            className="absolute inset-0 m-auto flex h-16 w-16 items-center justify-center rounded-full bg-white/20 backdrop-blur-md transition hover:bg-white/30"
          >
            <Play size={26} className="ml-1 fill-white text-white" />
          </button>
          <span className="absolute bottom-3 left-3 rounded-full bg-black/50 px-2.5 py-1 text-[11px] font-medium uppercase tracking-wider text-white backdrop-blur-sm">Live</span>
        </div>
      )}
    </div>
  );
}

export function AssetViewer({ asset, metadata, hlsUrl, livePhotoMotionUrl, loading, error, prevAssetId, nextAssetId }: {
  asset: Asset | null; metadata?: Record<string, unknown>; hlsUrl?: string; livePhotoMotionUrl?: string; loading: boolean; error: string | null;
  prevAssetId?: string; nextAssetId?: string;
}) {
  const [infoOpen, setInfoOpen] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [deleteError, setDeleteError] = useState("");
  const router = useRouter();
  const queryClient = useQueryClient();
  const { isMobile } = useDevice();
  const { t, locale } = useI18n();

  // 原图/原始视频：按资产存储节点解析（CDN 优先，回退后端 /media/ 代理）
  const mediaSrc = useMediaUrl(asset?.object_key, asset?.storage_config_id, asset?.moderation_status);

  // 双击缩放状态
  const [zoomLevel, setZoomLevel] = useState(1);
  const [panOffset, setPanOffset] = useState({ x: 0, y: 0 });
  const [isDragging, setIsDragging] = useState(false);
  const dragStart = useRef({ x: 0, y: 0 });
  const panStart = useRef({ x: 0, y: 0 });
  const mediaContainerRef = useRef<HTMLDivElement>(null);
  const lastClickTime = useRef(0);

  // 后端返回相对路径（/media/...），补上后端 origin 供 <img>/<video> 直接访问；
  // 空路径返回 undefined（后端未提供 hls_url 时直接播放原始文件，不请求 m3u8）
  const resolveMediaUrl = (path?: string) => (path ? (path.startsWith("http") ? path : `${MEDIA_ORIGIN}${path}`) : undefined);
  const hlsFullUrl = resolveMediaUrl(hlsUrl);
  const motionFullUrl = resolveMediaUrl(livePhotoMotionUrl);

  async function handleDelete() {
    if (!asset || deleting) return;
    setDeleteDialogOpen(false);
    setDeleting(true);
    try {
      await deleteAsset(asset.id);
      router.push(ROUTES.library);
    } catch {
      setDeleting(false);
      setDeleteError(t("common:viewer.deleteFailed"));
    }
  }

  // 双击缩放切换
  const handleMediaClick = useCallback(() => {
    const now = Date.now();
    if (now - lastClickTime.current < 300) {
      // 双击：切换缩放
      setZoomLevel(prev => prev === 1 ? 2 : 1);
      setPanOffset({ x: 0, y: 0 });
      lastClickTime.current = 0;
    } else {
      lastClickTime.current = now;
    }
  }, []);

  // 鼠标滚轮缩放
  const handleWheel = useCallback((e: React.WheelEvent) => {
    e.preventDefault();
    setZoomLevel(prev => {
      const delta = e.deltaY > 0 ? -0.25 : 0.25;
      const next = Math.max(0.5, Math.min(5, prev + delta));
      return Math.round(next * 4) / 4; // 以 0.25 为步长
    });
  }, []);

  // 拖拽平移（缩放状态下）
  const handleMouseDown = useCallback((e: React.MouseEvent) => {
    if (zoomLevel <= 1) return;
    setIsDragging(true);
    dragStart.current = { x: e.clientX, y: e.clientY };
    panStart.current = { x: panOffset.x, y: panOffset.y };
  }, [zoomLevel, panOffset]);

  // ---- 触屏手势（移动端专用）----
  const touchState = useRef({
    startX: 0,
    startY: 0,
    startTime: 0,
    initialPinchDist: 0,
    initialScale: 1,
    isPinching: false,
    isSwiping: false,
    isPullingDown: false,
    pullStartY: 0,
  });
  const [dismissOffset, setDismissOffset] = useState(0);
  const [dismissOpacity, setDismissOpacity] = useState(1);

  const handleTouchStart = useCallback((e: React.TouchEvent) => {
    const touches = e.touches;
    setDismissOffset(0);
    setDismissOpacity(1);
    if (touches.length === 2) {
      // 双指缩放开始
      touchState.current.isPinching = true;
      touchState.current.isSwiping = false;
      touchState.current.initialScale = zoomLevel;
      const dx = touches[1].clientX - touches[0].clientX;
      const dy = touches[1].clientY - touches[0].clientY;
      touchState.current.initialPinchDist = Math.hypot(dx, dy);
    } else if (touches.length === 1) {
      touchState.current.startX = touches[0].clientX;
      touchState.current.startY = touches[0].clientY;
      touchState.current.startTime = Date.now();
      touchState.current.isSwiping = true;
      touchState.current.isPinching = false;
      touchState.current.isPullingDown = false;
    }
  }, [zoomLevel]);

  const handleTouchMove = useCallback((e: React.TouchEvent) => {
    const touches = e.touches;
    if (touchState.current.isPinching && touches.length >= 2) {
      const dx = touches[1].clientX - touches[0].clientX;
      const dy = touches[1].clientY - touches[0].clientY;
      const dist = Math.hypot(dx, dy);
      if (touchState.current.initialPinchDist > 0) {
        const newScale = Math.max(0.5, Math.min(5, touchState.current.initialScale * (dist / touchState.current.initialPinchDist)));
        setZoomLevel(Math.round(newScale * 4) / 4);
      }
    } else if (touchState.current.isSwiping && zoomLevel <= 1 && touches.length === 1) {
      const dx = touches[0].clientX - touchState.current.startX;
      const dy = touches[0].clientY - touchState.current.startY;
      // 仅在顶部时触发下拉关闭
      if (!touchState.current.isPullingDown && dy > Math.abs(dx) && dy > 20 && window.scrollY <= 0) {
        touchState.current.isPullingDown = true;
      }
      if (touchState.current.isPullingDown) {
        setDismissOffset(Math.max(0, dy - 20));
        setDismissOpacity(Math.max(0, 1 - (dy - 20) / 300));
      }
    }
  }, [zoomLevel]);

  const handleTouchEnd = useCallback((e: React.TouchEvent) => {
    if (touchState.current.isPullingDown) {
        if (dismissOffset > 150) {
          router.push(ROUTES.library);
        } else {
          setDismissOffset(0);
          setDismissOpacity(1);
        }
        touchState.current.isPullingDown = false;
         return;
      }
    if (touchState.current.isPinching) {
      touchState.current.isPinching = false;
      if (zoomLevel <= 1.05) {
        setZoomLevel(1);
        setPanOffset({ x: 0, y: 0 });
      }
    }
    if (touchState.current.isSwiping && zoomLevel <= 1) {
      touchState.current.isSwiping = false;
      const dx = (e.changedTouches[0]?.clientX ?? 0) - touchState.current.startX;
      const dt = Date.now() - touchState.current.startTime;
      const velocity = dt > 0 ? Math.abs(dx) / dt : 0;
      if (Math.abs(dx) > 60 || velocity > 0.3) {
        if (dx < -60 && nextAssetId) {
          router.push(`/asset/${nextAssetId}`);
        } else if (dx > 60 && prevAssetId) {
          router.push(`/asset/${prevAssetId}`);
        }
      }
    }
  }, [zoomLevel, dismissOffset, prevAssetId, nextAssetId, router]);

  const handleMouseMove = useCallback((e: React.MouseEvent) => {
    if (!isDragging) return;
    const dx = e.clientX - dragStart.current.x;
    const dy = e.clientY - dragStart.current.y;
    setPanOffset({ x: panStart.current.x + dx, y: panStart.current.y + dy });
  }, [isDragging]);

  const handleMouseUp = useCallback(() => {
    setIsDragging(false);
  }, []);

  // 缩放控制按钮
  const zoomIn = () => setZoomLevel(prev => Math.min(5, prev + 0.5));
  const zoomOut = () => {
    setZoomLevel(prev => {
      const next = Math.max(0.5, prev - 0.5);
      if (next <= 1) setPanOffset({ x: 0, y: 0 });
      return next;
    });
  };
  const resetZoom = () => { setZoomLevel(1); setPanOffset({ x: 0, y: 0 }); };

  // 键盘导航（到达边界时提示，不跳转）
  const [edgeHint, setEdgeHint] = useState<string | null>(null);
  const edgeHintTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const showEdgeHint = useCallback((msg: string) => {
    setEdgeHint(msg);
    if (edgeHintTimer.current) clearTimeout(edgeHintTimer.current);
    edgeHintTimer.current = setTimeout(() => setEdgeHint(null), 1800);
  }, []);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "ArrowLeft") {
        if (prevAssetId) router.push(`/asset/${prevAssetId}`);
        else showEdgeHint(t("common:viewer.firstAssetHint"));
      } else if (e.key === "ArrowRight") {
        if (nextAssetId) router.push(`/asset/${nextAssetId}`);
        else showEdgeHint(t("common:viewer.lastAssetHint"));
      } else if (e.key === "Escape") {
        // 放大态先复位；否则退出查看器（无历史时回文件库）
        if (zoomLevel > 1) resetZoom();
        else if (window.history.length > 1) router.back();
        else router.push(ROUTES.library);
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => {
      window.removeEventListener("keydown", handleKeyDown);
      if (edgeHintTimer.current) clearTimeout(edgeHintTimer.current);
    };
  }, [prevAssetId, nextAssetId, zoomLevel, router, showEdgeHint, t]);

  // 预加载相邻媒体（Spec 10）：空闲时预取上一张/下一张的详情，并把图片字节预热进浏览器缓存，
  // 左右切换时不再白屏等待。审核未通过的资产由 mediaUrl 只给代理链接，不会预热出 CDN 直链。
  useEffect(() => {
    const neighbors = [prevAssetId, nextAssetId].filter((id): id is string => Boolean(id));
    if (neighbors.length === 0) return;
    let cancelled = false;
    const prefetch = async () => {
      for (const id of neighbors) {
        try {
          const detail = await queryClient.fetchQuery({
            queryKey: ["asset", id],
            queryFn: () => fetchAssetDetail(id),
          }) as AssetDetail | undefined;
          if (cancelled || !detail) continue;
          if (detail.asset?.media_type === "image" && detail.url) {
            const img = new window.Image();
            img.decoding = "async";
            img.src = detail.url;
          }
        } catch {
          // 邻居不可访问（已删除/无权限）时静默忽略，不影响当前查看
        }
      }
    };
    const idle = (window.requestIdleCallback ?? ((cb: () => void) => window.setTimeout(cb, 400)))(() => void prefetch());
    return () => {
      cancelled = true;
      if (typeof idle === "number") window.clearTimeout(idle);
    };
  }, [prevAssetId, nextAssetId, queryClient]);

  if (loading) {
    return (
      <div className="flex h-screen items-center justify-center bg-black">
        <div className="flex flex-col items-center gap-4">
          <div className="h-12 w-12 animate-spin rounded-full border-[3px] border-white/15 border-t-white/80" />
          <p className="text-sm text-white/40">{t("common:common.loading")}</p>
        </div>
      </div>
    );
  }

  if (error || !asset) {
    return (
      <div className="flex h-screen flex-col items-center justify-center gap-4 bg-background">
        <div className="flex h-20 w-20 items-center justify-center rounded-full bg-surface">
          <Info size={32} strokeWidth={1.2} className="text-muted" />
        </div>
        <p className="text-lg font-medium text-foreground">{error ? t("common:viewer.loadFailed") : t("common:viewer.notFoundTitle")}</p>
        <p className="text-sm text-muted">{error ?? t("common:viewer.notFoundHint")}</p>
        <Link href={ROUTES.library} className="mt-4 inline-flex items-center gap-2 rounded-full bg-accent px-6 py-3 text-[15px] font-semibold text-white transition hover:brightness-105">
          <ChevronLeft size={18} /> {t("common:viewer.backToLibrary")}
        </Link>
      </div>
    );
  }

  const mediaUrl = mediaSrc;
  const isVideo = asset.media_type === "video";
  const isLivePhoto = asset.media_type === "live_photo";
  const isImage = !isVideo && !isLivePhoto;
  return (
    <div
      className="relative bg-black select-none no-select"
      style={{
        height: "100dvh",
        transform: `translateY(${dismissOffset}px)`,
        opacity: dismissOpacity,
        transition: dismissOffset > 0 ? "none" : "transform 0.3s ease, opacity 0.3s ease",
      }}
    >
      {/* Top controls — Apple Photos style */}
      <header className="absolute left-0 right-0 top-0 z-20 flex items-start justify-between gap-2 px-3 py-3 sm:items-center sm:px-4 sm:py-4">
        <Link href={ROUTES.library} className="inline-flex items-center gap-1.5 rounded-full bg-white/10 px-3 py-2 text-sm font-medium text-white backdrop-blur-md transition hover:bg-white/20">
          <ArrowLeft size={16} /> {t("common:nav.library")}
        </Link>
        <div className="flex max-w-[calc(100vw-112px)] flex-wrap items-center justify-end gap-1 sm:max-w-none sm:flex-nowrap sm:gap-1.5">
          {isImage && zoomLevel > 1 && (
            <>
              <button onClick={zoomOut} title={t("common:viewer.zoomOut")} aria-label={t("common:viewer.zoomOut")} className="rounded-full bg-white/10 p-2.5 text-white backdrop-blur-md transition hover:bg-white/20">
                <ZoomOut size={17} />
              </button>
              <span className="rounded-full bg-white/10 px-2.5 py-1 text-xs text-white backdrop-blur-md">{Math.round(zoomLevel * 100)}%</span>
              <button onClick={zoomIn} title={t("common:viewer.zoomIn")} aria-label={t("common:viewer.zoomIn")} className="rounded-full bg-white/10 p-2.5 text-white backdrop-blur-md transition hover:bg-white/20">
                <ZoomIn size={17} />
              </button>
              <button onClick={resetZoom} title={t("common:common.reset")} aria-label={t("common:viewer.resetZoom")} className="rounded-full bg-white/10 px-3 py-1.5 text-xs text-white backdrop-blur-md transition hover:bg-white/20">
                1:1
              </button>
            </>
          )}
          <button onClick={() => setShareOpen(true)} title={t("common:viewer.shareSheetTitle")} aria-label={t("common:viewer.shareSheetTitle")} className="hidden rounded-full bg-white/10 p-2.5 text-white backdrop-blur-md transition hover:bg-white/20 sm:inline-flex">
            <Link2 size={17} />
          </button>
          <button onClick={() => setInfoOpen(true)} title={t("common:viewer.infoButton")} aria-label={t("common:viewer.infoButton")} className="hidden rounded-full bg-white/10 p-2.5 text-white backdrop-blur-md transition hover:bg-white/20 sm:inline-flex">
            <Info size={17} />
          </button>
          <button onClick={() => setDeleteDialogOpen(true)} disabled={deleting} title={t("common:common.delete")} aria-label={t("common:viewer.deleteFile")} className="hidden rounded-full bg-white/10 p-2.5 text-white backdrop-blur-md transition hover:bg-red-500/80 disabled:opacity-50 sm:inline-flex">
            <Trash2 size={17} />
          </button>
        </div>
      </header>

      {/* 左右导航按钮（到达边界时置灰并提示） */}
      {prevAssetId ? (
        <Link
          href={`/asset/${prevAssetId}`}
          className="absolute left-4 top-1/2 z-10 -translate-y-1/2 rounded-full bg-white/10 p-3 text-white backdrop-blur-md transition hover:bg-white/25"
          title={t("common:viewer.prevAsset")}
        >
          <ChevronLeft size={24} />
        </Link>
      ) : (
        <button
          onClick={() => showEdgeHint(t("common:viewer.firstAssetHint"))}
          className="absolute left-4 top-1/2 z-10 -translate-y-1/2 cursor-not-allowed rounded-full bg-white/5 p-3 text-white/30 backdrop-blur-md"
          title={t("common:viewer.firstAssetTitle")}
          aria-label={t("common:viewer.firstAssetTitle")}
        >
          <ChevronLeft size={24} />
        </button>
      )}
      {nextAssetId ? (
        <Link
          href={`/asset/${nextAssetId}`}
          className="absolute right-4 top-1/2 z-10 -translate-y-1/2 rounded-full bg-white/10 p-3 text-white backdrop-blur-md transition hover:bg-white/25"
          title={t("common:viewer.nextAsset")}
        >
          <ChevronRight size={24} />
        </Link>
      ) : (
        <button
          onClick={() => showEdgeHint(t("common:viewer.lastAssetHint"))}
          className="absolute right-4 top-1/2 z-10 -translate-y-1/2 cursor-not-allowed rounded-full bg-white/5 p-3 text-white/30 backdrop-blur-md"
          title={t("common:viewer.lastAssetTitle")}
          aria-label={t("common:viewer.lastAssetTitle")}
        >
          <ChevronRight size={24} />
        </button>
      )}

      {/* 边界提示（第一张 / 最后一张） */}
      {edgeHint && (
        <p className="pointer-events-none absolute bottom-24 left-1/2 z-20 -translate-x-1/2 whitespace-nowrap rounded-full bg-black/75 px-4 py-2 text-sm text-white">
          {edgeHint}
        </p>
      )}

      {/* Media content — centered with zoom/drag support */}
      <div
        ref={mediaContainerRef}
        className="flex h-full items-center justify-center overflow-hidden"
        onClick={handleMediaClick}
        onWheel={handleWheel}
        onMouseDown={handleMouseDown}
        onMouseMove={handleMouseMove}
        onMouseUp={handleMouseUp}
        onMouseLeave={handleMouseUp}
        onTouchStart={handleTouchStart}
        onTouchMove={handleTouchMove}
        onTouchEnd={handleTouchEnd}
        style={{ cursor: zoomLevel > 1 ? (isDragging ? "grabbing" : "grab") : "default" }}
      >
        {asset.moderation_status === "blocked" ? (
          <div className="flex flex-col items-center justify-center gap-4 px-8 text-center">
            <div className="flex h-20 w-20 items-center justify-center rounded-full bg-white/10">
              <ShieldAlert size={34} className="text-red-400" />
            </div>
            <p className="text-lg font-semibold text-white">{t("common:viewer.blockedTitle")}</p>
            <p className="max-w-sm text-sm leading-relaxed text-white/50">
              {t("common:viewer.blockedHint")}
            </p>
          </div>
        ) : asset.moderation_status === "pending-review" ? (
          // 审核通过前媒体不可外发（/media/ 拦截），明确告知状态而不是显示坏图
          <div className="flex flex-col items-center justify-center gap-4 px-8 text-center">
            <div className="flex h-20 w-20 items-center justify-center rounded-full bg-white/10">
              <LoaderCircle size={34} className="animate-spin text-white/80" />
            </div>
            <p className="text-lg font-semibold text-white">{t("common:viewer.pendingTitle")}</p>
            <p className="max-w-sm text-sm leading-relaxed text-white/50">
              {t("common:viewer.pendingHint")}
            </p>
          </div>
        ) : isVideo ? (
          <div className="max-h-[70vh] max-w-full px-4">
            <HLSVideo hlsUrl={hlsFullUrl} fallbackUrl={mediaUrl} assetKey={asset.id} className="max-h-[70vh] max-w-full rounded-xl shadow-2xl" />
          </div>
        ) : isLivePhoto ? (
          <LivePhoto imageUrl={mediaUrl} motionUrl={motionFullUrl} name={asset.original_name} />
        ) : (
          <div
            className="relative flex items-center justify-center transition-transform duration-200 ease-out"
            style={{
              transform: `scale(${zoomLevel}) translate(${panOffset.x}px, ${panOffset.y}px)`,
              maxWidth: zoomLevel > 1 ? "none" : "100%",
              maxHeight: zoomLevel > 1 ? "none" : "100%",
            }}
          >
            <Image
              src={mediaUrl}
              alt={asset.original_name}
              fill
              className="!relative max-h-[90vh] max-w-[90vw] object-contain"
              unoptimized
              sizes="100vw"
              priority
              draggable={false}
            />
          </div>
        )}
      </div>

      {/* Bottom gradient with filename */}
      <div className="pointer-events-none absolute bottom-0 left-0 right-0 z-10 bg-gradient-to-t from-black/70 via-black/30 to-transparent px-4 pb-24 pt-6 sm:px-6 sm:py-8">
        <p className="max-w-[min(72vw,720px)] truncate text-[15px] font-medium text-white" title={asset.original_name}>{asset.original_name}</p>
        <p className="mt-1 text-[13px] text-white/50">{new Date(asset.created_at).toLocaleString(locale)}</p>
      </div>

      {/* 移动端拇指区操作栏（Spec 10）：贴近屏幕底部并避开安全区，不被浏览器工具栏遮挡 */}
      <div className="absolute inset-x-0 bottom-0 z-20 flex items-center justify-around gap-1 border-t border-white/10 bg-black/60 px-2 pt-2 backdrop-blur-xl sm:hidden [padding-bottom:calc(env(safe-area-inset-bottom,0px)+8px)]">
        <a
          href={mediaSrc}
          download={asset.original_name}
          className="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl py-1 text-[11px] font-medium text-white/85 transition active:bg-white/10"
        >
          <Download size={19} strokeWidth={1.8} />
          {t("common:viewer.download")}
        </a>
        <button
          type="button"
          onClick={() => setShareOpen(true)}
          className="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl py-1 text-[11px] font-medium text-white/85 transition active:bg-white/10"
        >
          <Link2 size={19} strokeWidth={1.8} />
          {t("common:viewer.share")}
        </button>
        <button
          type="button"
          onClick={() => setInfoOpen(true)}
          className="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl py-1 text-[11px] font-medium text-white/85 transition active:bg-white/10"
        >
          <Info size={19} strokeWidth={1.8} />
          {t("common:viewer.details")}
        </button>
        <button
          type="button"
          onClick={() => setDeleteDialogOpen(true)}
          disabled={deleting}
          className="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl py-1 text-[11px] font-medium text-red-300 transition active:bg-red-500/15 disabled:opacity-50"
        >
          <Trash2 size={19} strokeWidth={1.8} />
          {t("common:common.delete")}
        </button>
      </div>

      <EXIFSheet asset={asset} metadata={metadata} open={infoOpen} onClose={() => setInfoOpen(false)} />
      <ShareSheet asset={asset} open={shareOpen} onClose={() => setShareOpen(false)} />
      <Dialog
        open={deleteDialogOpen}
        title={t("common:viewer.deleteFile")}
        message={t("common:viewer.deleteDialogMessage")}
        onConfirm={handleDelete}
        onCancel={() => setDeleteDialogOpen(false)}
        variant="danger"
        confirmLabel={t("common:common.delete")}
      />
      {/* 移动端删除确认（覆盖原生 dialog 在移动端的布局问题） */}
      {isMobile && (
        <ConfirmDialog
          open={deleteDialogOpen}
          title={t("common:viewer.deleteFile")}
          message={t("common:viewer.deleteDialogMessage")}
          onConfirm={handleDelete}
          onCancel={() => setDeleteDialogOpen(false)}
          variant="danger"
          confirmLabel={t("common:common.delete")}
        />
      )}
      {(error || deleteError) && <p className="absolute top-4 left-1/2 -translate-x-1/2 rounded-full bg-error/90 px-4 py-2 text-sm text-white">{error ?? deleteError}</p>}
    </div>
  );
}
