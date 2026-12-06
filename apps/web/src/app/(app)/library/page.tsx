"use client";

import { useState, useCallback, useEffect, useRef } from "react";
import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { Images, LogIn, Upload, Search, LayoutGrid, List, X, Film, FileUp, FolderUp } from "lucide-react";
import Link from "next/link";
import { MediaGrid } from "@/components/media-grid";
import { Menu } from "@/components/ui/menu";
import { useMounted } from "@/components/ui/use-media";
import { useLibraryView } from "@/lib/view-preference";
import { useI18n } from "@/lib/i18n/provider";
import { UploadQueuePanel } from "@/components/upload-queue-panel";
import { fetchTimeline, searchAssets, type TimelineGroup, type Asset } from "@/lib/api";
import type { ZoomLevel } from "@/components/timeline-header";
import { useAuth } from "@/lib/auth-context";
import { ROUTES } from "@/lib/routes";
import { useAssetEvents } from "@/lib/useAssetEvents";
import { useToast } from "@/components/user-toast";
import { useUploadQueue } from "@/lib/upload-queue";
import { MobileUpload } from "@/components/mobile-upload";
import { useDevice } from "@/lib/device";
import { useMediaUrl } from "@/lib/media";


// 视图偏好（网格/列表、缩略图大小）由 useLibraryView 统一读写 localStorage，
// 刷新与跨标签页保持；此处不再需要本地 AssetView 类型。

function fmtBytes(b: number): string {
  if (b < 1024) return `${b} B`;
  if (b < 1024 * 1024) return `${(b / 1024).toFixed(1)} KB`;
  if (b < 1024 * 1024 * 1024) return `${(b / (1024 * 1024)).toFixed(1)} MB`;
  return `${(b / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

// 搜索态可选的媒体类型：值直接对应 /assets/search?media_type=，前端不新增过滤语义
const SEARCH_MEDIA_TYPES = [
  { value: "", labelKey: "common.all" },
  { value: "image", labelKey: "ui.typeImage" },
  { value: "video", labelKey: "ui.typeVideo" },
  { value: "live_photo", labelKey: "ui.typeLivePhoto" },
] as const;

const MEDIA_TYPE_LABEL_KEYS: Record<string, string> = {
  image: "ui.typeImage",
  video: "ui.typeVideo",
  live_photo: "ui.typeLivePhoto",
};

/** 文件列表的一行（缩略图 + 名称 + 类型/大小 + 日期）。 */
function FileRow({ asset }: { asset: Asset }) {
  const { t } = useI18n();
  const src = useMediaUrl(asset.object_key, asset.storage_config_id, asset.moderation_status);
  const isHeic = /heic|heif/i.test(asset.mime_type);
  const rowSrc = isHeic && src ? `${src}.derived/image.webp` : src;
  const date = new Date(asset.shot_at ?? asset.created_at).toLocaleDateString("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit" });
  return (
    <Link href={ROUTES.assetDetail(asset.id)} className="flex items-center gap-3 rounded-xl px-3 py-2 transition hover:bg-surface">
      <span className="flex h-11 w-11 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-surface-raised">
        {asset.media_type === "video" ? (
          rowSrc ? <video src={rowSrc} muted playsInline preload="metadata" className="h-full w-full object-cover" /> : <Film size={16} className="text-muted" />
        ) : rowSrc ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={`${rowSrc}?w=96`} alt="" loading="lazy" className="h-full w-full object-cover" />
        ) : (
          <Images size={16} className="text-muted" />
        )}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm font-medium">{asset.original_name || t("common:library.unnamedFile")}</span>
        <span className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
          <span>{MEDIA_TYPE_LABEL_KEYS[asset.media_type] ? t(MEDIA_TYPE_LABEL_KEYS[asset.media_type]) : asset.media_type} · {fmtBytes(asset.size_bytes)}</span>
          {asset.moderation_status === "pending-review" && (
            <span className="inline-flex items-center rounded-full bg-accent-soft px-1.5 py-0.5 text-[11px] text-accent">{t("common:library.reviewing")}</span>
          )}
        </span>
      </span>
      <span className="shrink-0 text-xs text-muted">{date}</span>
    </Link>
  );
}

/** 文件列表视图：按月分组（复用 timeline 数据渲染）。 */
function FileList({ groups, loading }: { groups: TimelineGroup[]; loading: boolean }) {
  const { t } = useI18n();
  return (
    <div className="flex-1 overflow-y-auto">
      <div className="mx-auto max-w-3xl px-6 pb-10 pt-4">
        {groups.map((g) => (
          <div key={g.date} className="mb-6">
            <h3 className="mb-2 px-3 text-sm font-semibold text-muted">
              {new Date(g.date + (g.date.length === 7 ? "-01" : "-01-01")).toLocaleDateString("zh-CN", { year: "numeric", month: "long" })}
              <span className="ml-2 text-xs font-normal">{t("common:library.groupCount", { n: g.assets.length })}</span>
            </h3>
            <div className="space-y-0.5">
              {g.assets.map((a) => <FileRow key={a.id} asset={a} />)}
            </div>
          </div>
        ))}
        {loading && (
          <div className="flex justify-center py-6">
            <div className="h-6 w-6 animate-spin rounded-full border-[3px] border-accent/20 border-t-accent" />
          </div>
        )}
      </div>
    </div>
  );
}

function groupByZoom(groups: TimelineGroup[], zoom: ZoomLevel): TimelineGroup[] {
  if (zoom === "all" || zoom === "days") return groups;
  const merged = new Map<string, TimelineGroup>();
  for (const g of groups) {
    const key = zoom === "months" ? g.date.slice(0, 7) : g.date.slice(0, 4);
    const existing = merged.get(key);
    if (existing) { existing.assets.push(...g.assets); }
    else { merged.set(key, { date: key, assets: [...g.assets] }); }
  }
  return Array.from(merged.values());
}

function EmptyLibrary({ isAuthError }: { isAuthError: boolean }) {
  const { t } = useI18n();
  return (
    <div className="flex flex-1 flex-col items-center justify-center px-6 pb-20">
      <div className="relative mb-8">
        <div className="absolute inset-0 rounded-full bg-accent-soft blur-3xl opacity-60" />
        <div className="relative flex h-24 w-24 items-center justify-center rounded-full bg-surface">
          <Images size={40} strokeWidth={1.2} className="text-accent" />
        </div>
      </div>
      <h2 className="text-2xl font-semibold tracking-[-0.025em] text-foreground">
        {isAuthError ? t("common:library.authTitle") : t("common:library.title")}
      </h2>
      <p className="mt-2 max-w-sm text-center text-[15px] leading-relaxed text-muted">
        {isAuthError
          ? t("common:library.authDesc")
          : t("common:library.firstDesc")}
      </p>
      <div className="mt-8 flex gap-3">
        {isAuthError ? (
          <>
            <Link href={ROUTES.login} className="inline-flex items-center gap-2 rounded-full bg-accent px-6 py-3 text-[15px] font-semibold text-white transition hover:brightness-105">
              <LogIn size={18} /> {t("auth:login")}
            </Link>
            <Link href={ROUTES.register} className="inline-flex items-center gap-2 rounded-full border border-line bg-surface px-6 py-3 text-[15px] font-medium text-foreground transition hover:bg-background">
              {t("auth:register")}
            </Link>
          </>
        ) : (
          <p className="text-sm text-muted">{t("common:library.dropHint")}</p>
        )}
      </div>
    </div>
  );
}

function acceptFiles(files: FileList | File[], addFiles: (files: File[]) => void) {
  const selected = Array.from(files).filter((file) => {
    if (file.type && (file.type.startsWith("image/") || file.type.startsWith("video/"))) return true;
    const ext = file.name.split(".").pop()?.toLowerCase() || "";
    return ["jpg","jpeg","png","gif","webp","heic","heif","mp4","mov","avi","webm"].includes(ext);
  });
  if (selected.length) addFiles(selected);
}

export default function LibraryPage() {
  const [zoom, setZoom] = useState<ZoomLevel>("days");
  const { isAuthenticated } = useAuth();
  const queryClient = useQueryClient();
  const toast = useToast();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const folderInputRef = useRef<HTMLInputElement>(null);
  const mounted = useMounted();
  // iOS Safari 不支持 webkitdirectory：只在浏览器真的支持时才给出「上传文件夹」入口
  const canUploadFolder = mounted && "webkitdirectory" in HTMLInputElement.prototype;
  const [dragOver, setDragOver] = useState(false);
  const addFiles = useUploadQueue((state) => state.addFiles);
  const setOnUploadSuccess = useUploadQueue((state) => state.setOnUploadSuccess);
  const { isMobile } = useDevice();
  const [mobileUploadOpen, setMobileUploadOpen] = useState(false);

  // 上传成功后刷新时间线
  useEffect(() => {
    setOnUploadSuccess(() => {
      queryClient.invalidateQueries({ queryKey: ["timeline"] });
    });
  }, [queryClient, setOnUploadSuccess]);

  const handleDeleted = useCallback(() => {
    queryClient.invalidateQueries({ queryKey: ["timeline"] });
  }, [queryClient]);

  // SSE: 监听资产状态更新，自动刷新时间线
  useAssetEvents({
    enabled: isAuthenticated,
    onUpdate: (event) => {
      if (event.status === "active" || event.status === "blocked") {
        queryClient.invalidateQueries({ queryKey: ["timeline"] });
        if (event.status === "active") {
          toast.success(t("common:library.newFileDone"));
        }
      }
    },
  });

  // 全局粘贴事件 —— Ctrl+V / Cmd+V 粘贴图片上传
  useEffect(() => {
    if (!isAuthenticated) return;
    const handler = (e: ClipboardEvent) => {
      if (!e.clipboardData?.files.length) return;
      const target = e.target as HTMLElement;
      if (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable) return;
      acceptFiles(e.clipboardData.files, addFiles);
    };
    window.addEventListener("paste", handler);
    return () => window.removeEventListener("paste", handler);
  }, [isAuthenticated, addFiles]);

  // 全窗口拖拽事件 —— 阻止浏览器默认行为 + 显示拖入提示
  useEffect(() => {
    if (!isAuthenticated) return;
    let counter = 0;
    const onDragEnter = (e: DragEvent) => {
      e.preventDefault(); e.stopPropagation();
      counter++;
      if (counter === 1) setDragOver(true);
    };
    const onDragOver = (e: DragEvent) => {
      e.preventDefault(); e.stopPropagation();
    };
    const onDragLeave = (e: DragEvent) => {
      e.preventDefault(); e.stopPropagation();
      counter--;
      if (counter <= 0) { counter = 0; setDragOver(false); }
    };
    const onDrop = (e: DragEvent) => {
      e.preventDefault(); e.stopPropagation();
      counter = 0; setDragOver(false);
      if (e.dataTransfer?.files.length) acceptFiles(e.dataTransfer.files, addFiles);
    };
    window.addEventListener("dragenter", onDragEnter);
    window.addEventListener("dragover", onDragOver);
    window.addEventListener("dragleave", onDragLeave);
    window.addEventListener("drop", onDrop);
    return () => {
      window.removeEventListener("dragenter", onDragEnter);
      window.removeEventListener("dragover", onDragOver);
      window.removeEventListener("dragleave", onDragLeave);
      window.removeEventListener("drop", onDrop);
    };
  }, [isAuthenticated, addFiles]);

  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading, error } =
    useInfiniteQuery({
      queryKey: ["timeline"],
      queryFn: ({ pageParam }) => fetchTimeline(pageParam as string | undefined),
      initialPageParam: undefined as string | undefined,
      getNextPageParam: (last) => last.next_cursor || undefined,
      staleTime: 30_000,
      retry: false,
    });

  const allGroups = data?.pages.flatMap((p) => p.items) ?? [];
  const displayGroups = groupByZoom(allGroups, zoom);
  const totalCount = allGroups.reduce((s, g) => s + g.assets.length, 0);

  // ---- 文件列表视图切换 + 搜索 ----
  const { view, setView, density, setDensity } = useLibraryView();
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  // 搜索态的类型筛选走后端已有的 media_type 参数；时间线视图不做类型筛选（后端无该参数）
  const [typeFilter, setTypeFilter] = useState("");
  const [searchResults, setSearchResults] = useState<Asset[]>([]);
  const [searching, setSearching] = useState(false);
  const isSearching = query.trim().length > 0;
  const visibleSearchResults = isSearching ? searchResults : [];

  useEffect(() => {
    if (!isSearching) {
      return;
    }
    const timer = window.setTimeout(async () => {
      setSearching(true);
      try {
        const res = await searchAssets(query.trim(), typeFilter || undefined, 50);
        setSearchResults(res.items);
      } catch {
        setSearchResults([]);
      } finally {
        setSearching(false);
      }
    }, 400);
    return () => window.clearTimeout(timer);
  }, [query, typeFilter, isSearching]);
  const isAuthError = error ? (error as Error).message.includes("401") || (error as Error).message.includes("unauthorized") : false;

  // 当前生效的筛选条件：以可逐个移除的标签呈现
  const activeFilters = [
    isSearching && { key: "query", label: t("ui.filterKeyword", { value: query.trim() }), clear: () => setQuery("") },
    typeFilter && { key: "type", label: t("ui.filterType", { value: t(MEDIA_TYPE_LABEL_KEYS[typeFilter] ?? "ui.typeImage") }), clear: () => setTypeFilter("") },
  ].filter(Boolean) as { key: string; label: string; clear: () => void }[];
  const clearAllFilters = () => {
    setQuery("");
    setTypeFilter("");
  };

  const handleLoadMore = useCallback(() => {
    if (hasNextPage && !isFetchingNextPage) fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage]);

  // 三条上传入口（选择/粘贴/拖拽）都带上当前选定的目标存储
  const acceptForUpload = useCallback((files: FileList | File[]) => acceptFiles(files, addFiles), [addFiles]);

  return (
    <main className="flex h-screen animate-page-enter flex-col bg-background">
      {/* 顶部：Tab 切换 + 时间线缩放（仅文件 Tab 显示） */}
      <header className="sticky top-0 z-20 border-b border-line/80 bg-background/80 backdrop-blur-2xl">
        <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-5 sm:gap-3">
          <div className="flex items-center gap-1">
          </div>
          {(
            <div className="flex flex-wrap items-center justify-end gap-2">
              {/* 搜索框 */}
              <div className="relative order-last w-full sm:order-none sm:w-auto">
                <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
                <input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder={t("common:library.searchPlaceholder")}
                  className="h-9 w-full rounded-full border border-line bg-surface pl-8 pr-7 text-[13px] outline-none transition-colors focus:border-accent sm:w-44 sm:focus:w-56"
                />
                {query && (
                  <button
                    onClick={() => setQuery("")}
                    className="absolute right-2 top-1/2 -translate-y-1/2 text-muted transition hover:text-foreground"
                    aria-label={t("common:library.clearSearch")}
                  >
                    <X size={13} />
                  </button>
                )}
              </div>
              {/* 视图切换 */}
              <div className="flex items-center gap-0.5 rounded-full border border-line bg-surface p-0.5">
                <button
                  onClick={() => setView("grid")}
                  aria-label={t("common:library.gridView")}
                  className={`rounded-full p-1.5 transition ${view === "grid" && !isSearching ? "bg-foreground text-background" : "text-muted hover:text-foreground"}`}
                >
                  <LayoutGrid size={14} />
                </button>
                <button
                  onClick={() => setView("list")}
                  aria-label={t("common:library.listView")}
                  className={`rounded-full p-1.5 transition ${view === "list" && !isSearching ? "bg-foreground text-background" : "text-muted hover:text-foreground"}`}
                >
                  <List size={14} />
                </button>
              </div>
              {/* 缩略图大小：只影响网格视图；与视图选择一起写入本地偏好，刷新后保持 */}
              {!isSearching && view === "grid" && (
                <div className="flex items-center gap-0.5 rounded-full border border-line bg-surface p-0.5" role="group" aria-label={t("ui.thumbSize")}>
                  {(["compact", "cozy", "large"] as const).map((d) => (
                    <button
                      key={d}
                      onClick={() => setDensity(d)}
                      aria-label={d === "compact" ? t("ui.thumbCompact") : d === "cozy" ? t("ui.thumbCozy") : t("ui.thumbLarge")}
                      aria-pressed={density === d}
                      className={`rounded-full px-2 py-1 text-[11px] font-medium transition ${density === d ? "bg-foreground text-background" : "text-muted hover:text-foreground"}`}
                    >
                      {d === "compact" ? t("ui.thumbCompact") : d === "cozy" ? t("ui.thumbCozy") : t("ui.thumbLarge")}
                    </button>
                  ))}
                </div>
              )}
              {!isSearching && totalCount > 0 && (
                <span className="text-[14px] font-normal text-muted">{totalCount.toLocaleString()}</span>
              )}
              {!isSearching && view === "grid" && ["days", "months", "years"].map((z) => (
                <button
                  key={z}
                  onClick={() => setZoom(z as ZoomLevel)}
                  className={`rounded-full px-3 py-1.5 text-xs font-medium transition ${
                    zoom === z ? "bg-foreground text-background" : "text-muted hover:text-foreground"
                  }`}
                >
                  {z === "days" ? t("common:library.zoomDay") : z === "months" ? t("common:library.zoomMonth") : t("common:library.zoomYear")}
                </button>
              ))}
            </div>
          )}
        </div>
        {/* 筛选行：搜索态的类型筛选（与关键词一起下发给 /assets/search，不做前端假筛选）
            + 生效条件的标签（逐个可移除，多项时一键清除）。
            放在独立一行：工具栏里的按钮会随搜索/视图状态增删，若把筛选项也塞进工具栏，
            用户点击时整行会重排，实测第一次点击会被浏览器判定为点在容器上而丢失。 */}
        {(isSearching || activeFilters.length > 0) && (
          <div className="flex flex-wrap items-center gap-1.5 border-t border-line/60 px-4 py-2 sm:px-5" data-testid="library-filters">
            {isSearching && (
              <div className="flex items-center gap-0.5 rounded-full border border-line bg-surface p-0.5" role="group" aria-label={t("ui.filterByType")} data-testid="library-type-filter">
                {SEARCH_MEDIA_TYPES.map((m) => (
                  <button
                    key={m.value}
                    onClick={() => setTypeFilter(m.value)}
                    aria-pressed={typeFilter === m.value}
                    className={`rounded-full px-2.5 py-1 text-[11px] font-medium transition ${
                      typeFilter === m.value ? "bg-foreground text-background" : "text-muted hover:text-foreground"
                    }`}
                  >
                    {t(m.labelKey)}
                  </button>
                ))}
              </div>
            )}
            {activeFilters.length > 0 && (
              <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label={t("ui.activeFilters")}>
                {activeFilters.map((f) => (
                  <span key={f.key} className="inline-flex max-w-[calc(100%-8px)] items-center gap-1 rounded-full bg-accent-soft py-1 pl-2.5 pr-1 text-[12px] font-medium text-accent">
                    <span className="truncate">{f.label}</span>
                    <button
                      onClick={f.clear}
                      aria-label={`${t("common.clear")} ${f.label}`}
                      className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full transition hover:bg-accent/15"
                    >
                      <X size={12} />
                    </button>
                  </span>
                ))}
                {activeFilters.length > 1 && (
                  <button onClick={clearAllFilters} className="ml-1 shrink-0 text-[12px] font-medium text-muted underline-offset-2 transition hover:text-foreground hover:underline">
                    {t("common.clearAll")}
                  </button>
                )}
              </div>
            )}
          </div>
        )}
      </header>

      {/* 文件 Tab 内容 */}
      {(
        <>
          {isLoading ? (
            /* 骨架屏：列数与行距对齐 MediaGrid 的日视图，避免加载时布局跳动 */
            <div className="flex-1 overflow-hidden px-4 pt-4" aria-busy="true" aria-label={t("common:library.loading")}>
              {[18, 12].map((count, section) => (
                <div key={section}>
                  <div className="skeleton-shimmer mb-3 h-4 w-24 rounded-md" />
                  <div className="grid grid-cols-3 gap-2 pb-8 sm:grid-cols-4 md:grid-cols-5 lg:grid-cols-6 xl:grid-cols-7">
                    {Array.from({ length: count }).map((_, i) => (
                      <div key={i} className="skeleton-shimmer aspect-square rounded-md" />
                    ))}
                  </div>
                </div>
              ))}
            </div>
          ) : isSearching ? (
            <div className="flex-1 overflow-y-auto">
              <div className="mx-auto max-w-3xl px-6 pb-10 pt-4">
                <h3 className="mb-2 px-3 text-sm font-semibold text-muted">{t("common:library.searchHeader", { q: query.trim(), n: visibleSearchResults.length })}</h3>
                {searching ? (
                  <div className="flex justify-center py-10">
                    <div className="h-6 w-6 animate-spin rounded-full border-[3px] border-accent/20 border-t-accent" />
                  </div>
                ) : visibleSearchResults.length === 0 ? (
                  <div className="flex flex-col items-center gap-3 py-16 text-muted">
                    <Search size={32} strokeWidth={1.3} />
                    <p className="text-sm">{t("common:library.noResults")}</p>
                  </div>
                ) : (
                  <div className="space-y-0.5">
                    {visibleSearchResults.map((a) => <FileRow key={a.id} asset={a} />)}
                  </div>
                )}
              </div>
            </div>
          ) : displayGroups.length === 0 ? (
            <EmptyLibrary isAuthError={isAuthError} />
          ) : view === "list" ? (
            <FileList groups={displayGroups} loading={isFetchingNextPage} />
          ) : (
            <MediaGrid groups={displayGroups} zoom={zoom} density={density} loading={isFetchingNextPage} hasMore={!!hasNextPage} onLoadMore={handleLoadMore} onDeleted={handleDeleted} />
          )}

          {/* 拖拽覆盖层 */}
          {dragOver && (
            <div className="pointer-events-none fixed inset-0 z-50 flex items-center justify-center border-[4px] border-accent bg-accent/8 backdrop-blur-[2px]">
              <div className="flex flex-col items-center gap-3 rounded-3xl bg-surface/90 px-10 py-8 shadow-lg backdrop-blur-xl">
                <div className="flex h-16 w-16 items-center justify-center rounded-full bg-accent-soft text-accent">
                  <Upload size={32} strokeWidth={1.5} />
                </div>
                <p className="text-lg font-semibold text-foreground">{t("common:library.dropTitle")}</p>
                <p className="text-sm text-muted">{t("common:library.dropFormats")}</p>
              </div>
            </div>
          )}

          {/* 隐藏的文件选择器：触屏设备放开 accept（iOS 上 image+video 混合导致视频不可选），
              由 acceptFiles 客户端过滤 */}
          <input
            ref={fileInputRef}
            type="file"
            accept={typeof window !== "undefined" && window.matchMedia?.("(pointer: coarse)").matches ? undefined : "image/*,video/*"}
            multiple
            className="sr-only"
            onChange={(e) => { if (e.target.files) acceptForUpload(e.target.files); e.target.value = ""; }}
          />
          {/* 整文件夹上传：非媒体文件由 acceptFiles 过滤掉，不会进队列 */}
          {canUploadFolder && (
            <input
              ref={folderInputRef}
              type="file"
              multiple
              className="sr-only"
              data-testid="library-folder-input"
              {...({ webkitdirectory: "", directory: "" } as React.InputHTMLAttributes<HTMLInputElement>)}
              onChange={(e) => { if (e.target.files) acceptForUpload(e.target.files); e.target.value = ""; }}
            />
          )}

          {/* FAB 悬浮上传按钮 — 移动端 bg-accent + 标签并打开相册/相机面板；
              桌面端保持简洁圆形，点击展开「选择文件 / 选择文件夹」 */}
          {isAuthenticated && (isMobile ? (
            <button
              onClick={() => setMobileUploadOpen(true)}
              className="group fixed bottom-6 right-5 z-20 flex h-16 w-16 items-center justify-center rounded-full bg-accent shadow-lg shadow-accent/25 ring-1 ring-accent/20 transition-all hover:scale-110 active:scale-95 pb-safe upload-pulse"
              aria-label={t("ui.uploadFiles")}
            >
              <Upload size={26} strokeWidth={1.4} className="text-white drop-shadow-sm" />
              <span className="mt-0.5 select-none text-[10px] font-semibold leading-none text-white/90">{t("ui.uploadShort")}</span>
            </button>
          ) : (
            <Menu
              align="start"
              ariaLabel={t("ui.uploadMenu")}
              trigger={
                <button
                  className="group fixed bottom-5 right-5 z-20 flex h-14 w-14 items-center justify-center rounded-full bg-surface-raised shadow-lg ring-1 ring-line transition-all hover:scale-110 hover:shadow-accent/20 active:scale-95"
                  aria-label={t("ui.uploadMenu")}
                >
                  <Upload size={22} strokeWidth={1.6} className="text-accent transition group-hover:text-accent/80" />
                </button>
              }
              items={[
                { key: "files", label: t("ui.uploadFiles"), icon: <FileUp size={16} />, onSelect: () => fileInputRef.current?.click() },
                ...(canUploadFolder
                  ? [{ key: "folder", label: t("ui.uploadFolder"), icon: <FolderUp size={16} />, onSelect: () => folderInputRef.current?.click() }]
                  : []),
              ]}
            />
          ))}

          {isAuthenticated && <UploadQueuePanel />}

          {/* 移动端上传选择面板 */}
          <MobileUpload
            open={mobileUploadOpen}
            onClose={() => setMobileUploadOpen(false)}
            onFilesSelected={(files) => {
              setMobileUploadOpen(false);
              addFiles(files);
            }}
          />
        </>
      )}
    </main>
  );
}
