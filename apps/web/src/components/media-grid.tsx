"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Image from "next/image";
import { useRouter } from "next/navigation";
import { Check, Download, FolderPlus, ImageIcon, LoaderCircle, Server, ShieldAlert, Trash2, X, Eye, Edit3, Link2 } from "lucide-react";
import type { Asset, TimelineGroup } from "@/lib/api";
import { deleteAsset, exportAssets } from "@/lib/api";
import { storageSourceLabel } from "@/lib/storage-source";
import { ROUTES } from "@/lib/routes";
import type { ZoomLevel } from "@/components/timeline-header";
import { AssetContextMenu, type ContextMenuAction } from "./asset-context-menu";
import { ActionSheet, type ActionSheetItem } from "./action-sheet";
import Dialog from "@/components/dialog";
import { AlbumPicker } from "./album-picker";
import { useToast } from "@/components/user-toast";
import { mediaUrl, useMediaUrl } from "@/lib/media";
import { useI18n } from "@/lib/i18n/provider";
import { Menu } from "@/components/ui/menu";
import { COPY_LINK_FORMATS, formatLink, isVideoKey, type LinkFormat } from "@/lib/link-format";
import { useDevice } from "@/lib/device";
import { ConfirmDialog } from "./confirm-dialog";
import { columnsForDensity, type ThumbDensity } from "@/lib/view-preference";

function StorageBadge({ asset }: { asset: Asset }) {
  if (!asset.storage) return null;
  const label = storageSourceLabel(asset.storage);
  return (
    <span
      title={label}
      className="absolute bottom-1.5 right-1.5 flex max-w-[70%] items-center gap-1 rounded-full bg-black/55 px-1.5 py-0.5 text-[10px] font-medium text-white backdrop-blur-sm"
    >
      <Server size={10} className="shrink-0" />
      <span className="truncate">{label}</span>
    </span>
  );
}

function AssetThumb({
  asset, selected, onToggleSelect, selectionActive, onContextMenu, onNavigate, onLongPress,
}: {
  asset: Asset; selected: boolean; selectionActive: boolean; onToggleSelect: (id: string, shiftKey?: boolean) => void;
  onContextMenu: (e: React.MouseEvent, assetId: string) => void;
  onNavigate: (assetId: string) => void;
  onLongPress?: (assetId: string) => void;
}) {
  const { t } = useI18n();
  const [loaded, setLoaded] = useState(false);
  // 失败按「哪张图失败」记录，而不是一个布尔：审核通过后媒体链接会从后端代理
  // 换成可直连的地址，若沿用布尔标记，缩略图会永远停在"加载失败"不再重试。
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const longPressTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const movedRef = useRef(false);
  const cardRef = useRef<HTMLDivElement>(null);
  const { isMobile } = useDevice();

  // 移动端长按 → 弹出 ActionSheet（而非进入多选）；桌面端长按 → 进入多选
  const handleTouchStart = useCallback(() => {
    movedRef.current = false;
    longPressTimer.current = setTimeout(() => {
      if (!movedRef.current) {
        if (isMobile && onLongPress) {
          onLongPress(asset.id);
        } else if (!selectionActive) {
          onToggleSelect(asset.id);
        }
      }
    }, 500);
  }, [asset.id, isMobile, selectionActive, onToggleSelect, onLongPress]);

  const handleTouchMove = useCallback(() => { movedRef.current = true; }, []);
  const handleTouchEnd = useCallback(() => { if (longPressTimer.current !== null) clearTimeout(longPressTimer.current); }, []);

  // 图片类一律尝试预览：HEIC/HEIF 浏览器无法解码，回退到 worker 产出的派生图
  // （image.webp）；派生图缺失时 onError 落占位。视频 / Live Photo 走各自分支。
  const isHeic = asset.media_type === "image" && /heic|heif/i.test(asset.mime_type);
  const isPreviewable = asset.media_type === "image";
  // 媒体链接按资产实际存储节点解析（节点配置 CDN → CDN 链接；否则回退后端 /media/ 代理）
  const mediaSrc = useMediaUrl(asset.object_key, asset.storage_config_id, asset.moderation_status);
  const previewSrc = isHeic && mediaSrc ? `${mediaSrc}.derived/image.webp` : mediaSrc;

  if (failedSrc !== null && failedSrc === previewSrc) {
    // 缩略图取不到也要保留存储来源：用户仍需知道这个文件存在哪
    return (
      <div className="relative flex aspect-square items-center justify-center bg-surface">
        <span className="text-[11px] text-muted">{t("common:common.loadFailed")}</span>
        <StorageBadge asset={asset} />
      </div>
    );
  }

  return (
    <div
      ref={cardRef}
      role="button"
      tabIndex={0}
      onClick={(e) => {
          if (selectionActive) { e.preventDefault(); onToggleSelect(asset.id, e.shiftKey); }
          else onNavigate(asset.id);
        }}
      onContextMenu={(e) => { e.preventDefault(); onContextMenu(e, asset.id); }}
      onTouchStart={handleTouchStart}
      onTouchMove={handleTouchMove}
      onTouchEnd={handleTouchEnd}
      onKeyDown={(e) => { if (e.key === "Enter") { if (selectionActive) onToggleSelect(asset.id); else onNavigate(asset.id); } }}
      className={`group relative block aspect-square overflow-hidden bg-surface focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset ${selectionActive ? "cursor-pointer" : "cursor-pointer"}`}
      style={{ contentVisibility: "auto" }}
    >
      <div className={`absolute inset-0 bg-surface transition-opacity duration-700 ${loaded ? "opacity-0" : "opacity-100"}`} />

      {asset.moderation_status === "blocked" ? (
        // 违规拦截：不发起媒体请求，直接显示拦截标识
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-1.5 bg-black/50">
          <ShieldAlert size={20} className="text-error" />
          <span className="text-[11px] font-medium text-white">{t("common:viewer.moderationBlocked")}</span>
        </div>
      ) : asset.moderation_status === "pending-review" ? (
        // 审核通过前 /media/ 不对外服务：明确显示「审核中」，而不是加载失败的空白
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-1.5 bg-surface-raised">
          <LoaderCircle size={20} className="animate-spin text-accent" />
          <span className="text-[11px] font-medium text-muted">{t("common:library.reviewing")}</span>
        </div>
      ) : isPreviewable ? (
        mediaSrc ? (
          <Image
            src={`${previewSrc}?w=600`}
            alt={asset.original_name || ""}
            fill
            sizes="(max-width: 640px) 50vw, (max-width: 1024px) 25vw, 16vw"
            className={`object-cover transition-all duration-700 ease-out ${
              loaded ? "opacity-100 scale-100" : "opacity-0 scale-[1.02]"
            } ${selectionActive ? "" : "group-hover:scale-[1.04]"}`}
            unoptimized
            onLoad={() => setLoaded(true)}
            onError={() => { setFailedSrc(previewSrc); setLoaded(false); }}
          />
        ) : null
      ) : (
        asset.media_type === "video" ? (
          // 视频缩略图：用 <video> 加载首帧预览（支持 Range 请求），悬停时播放
          mediaSrc ? (
            <video
              src={mediaSrc}
              muted
              playsInline
              preload="metadata"
              className="absolute inset-0 h-full w-full object-cover"
              onMouseEnter={(e) => { if (!selectionActive) e.currentTarget.play().catch(() => {}); }}
              onMouseLeave={(e) => { const v = e.currentTarget; v.pause(); try { v.currentTime = 0; } catch { /* ignore */ } }}
            />
          ) : null
        ) : asset.media_type === "live_photo" ? (
          <div className="absolute inset-0 flex items-center justify-center bg-gradient-to-br from-surface to-surface-raised">
            <span className="text-[11px] font-semibold uppercase tracking-widest text-muted">LIVE</span>
          </div>
        ) : (
          <div className="absolute inset-0 flex items-center justify-center bg-gradient-to-br from-surface to-surface-raised">
            <ImageIcon size={24} strokeWidth={1.3} className="text-muted" />
          </div>
        )
      )}

      <div className="pointer-events-none absolute inset-x-0 bottom-0 h-12 bg-gradient-to-t from-black/30 to-transparent opacity-0 transition-opacity duration-300 group-hover:opacity-100" />

      {asset.media_type !== "image" && (
        <span className="absolute bottom-1.5 left-1.5 flex items-center gap-1 rounded-full bg-black/55 px-2 py-0.5 text-[10px] font-medium text-white backdrop-blur-sm">
          {asset.media_type === "video" && "\u25B6"}
          {asset.media_type === "live_photo" && "\u25CE LIVE"}
        </span>
      )}

      {asset.storage && <StorageBadge asset={asset} />}

      <span
        className={`absolute inset-0 transition-colors ${selected ? "bg-accent/25" : ""} ${selectionActive ? "group-hover:bg-black/10" : ""}`}
      />
      <span
        role="checkbox"
        aria-checked={selected}
        aria-label={selected ? t("common:mediaGrid.unselectPhoto", { name: asset.original_name }) : t("common:mediaGrid.selectPhoto", { name: asset.original_name })}
        onClick={(e) => { e.preventDefault(); e.stopPropagation(); onToggleSelect(asset.id); }}
        className={`absolute right-2 top-2 z-10 flex h-6 w-6 cursor-pointer items-center justify-center rounded-full border-2 transition-all ${
          selected ? "border-accent bg-accent text-white" : "border-white/80 bg-black/30 text-transparent"
        } ${selected || selectionActive ? "scale-100 opacity-100" : "scale-75 opacity-0 group-hover:scale-100 group-hover:opacity-100"}`}
      >
        <Check size={13} strokeWidth={3} />
      </span>
    </div>
  );
}

function SectionHeader({ date }: { date: string }) {
  const { t } = useI18n();
  let label = date;
  if (/^\d{4}-\d{2}$/.test(date)) {
    // 月视图：date 形如 "2026-08"
    label = new Date(date + "-01T00:00:00").toLocaleDateString("zh-CN", { year: "numeric", month: "long" });
  } else if (/^\d{4}$/.test(date)) {
    // 年视图：date 形如 "2026"
    label = t("common:mediaGrid.yearHeader", { year: date });
  } else if (/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    label = new Date(date + "T00:00:00").toLocaleDateString("zh-CN", { year: "numeric", month: "long", day: "numeric", weekday: "short" });
  }
  return (
    <h2 className="sticky top-0 z-10 bg-background/80 px-3 py-3 text-[13px] font-semibold tracking-tight text-foreground backdrop-blur-xl">
      {label}
    </h2>
  );
}

const SECTION_HEADER_H = 44; // 吸顶日期头高度（py-3 + 行高）
const GRID_GAP = 8;
const PADDING_X = 32;

/** 网格列数：基础列数随视口增大；zoom 级别进一步缩放（日=大图，全部=小图）；density 再微调一档 */
function columnCount(viewportWidth: number, zoom: ZoomLevel, density: ThumbDensity): number {
  const base = viewportWidth < 640 ? 3 : viewportWidth < 768 ? 4 : viewportWidth < 1024 ? 5 : viewportWidth < 1280 ? 6 : 7;
  const step = zoom === "days" ? 0 : zoom === "months" ? 1 : zoom === "years" ? 2 : 3;
  return columnsForDensity(base + step, density);
}

export function MediaGrid({
  groups, loading, hasMore, onLoadMore, onDeleted, zoom = "days", density = "cozy",
}: {
  groups: TimelineGroup[]; loading: boolean; hasMore: boolean; onLoadMore: () => void; onDeleted?: () => void;
  zoom?: ZoomLevel; density?: ThumbDensity;
}) {
  const router = useRouter();
  const [selection, setSelection] = useState<Set<string>>(new Set());
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState("");
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [copyingLinks, setCopyingLinks] = useState(false);
  const [albumPickerOpen, setAlbumPickerOpen] = useState(false);
  const [albumTargetIds, setAlbumTargetIds] = useState<string[]>([]);
  const toast = useToast();
  const { t } = useI18n();

  // 右键菜单状态
  const [contextMenu, setContextMenu] = useState<{ x: number; y: number; assetId: string } | null>(null);

  // Shift 范围选择追踪
  const lastToggledRef = useRef<string | null>(null);

  const selectionActive = selection.size > 0;

  // 移动端 ActionSheet 状态（长按资产时弹出）
  const [mobileActionSheet, setMobileActionSheet] = useState<{ assetId: string } | null>(null);
  // 移动端删除二次确认
  const [mobileDeleteTarget, setMobileDeleteTarget] = useState<string | null>(null);

  // 移动端长按回调
  const handleMobileLongPress = useCallback((assetId: string) => {
    setMobileActionSheet({ assetId });
  }, []);

  // 移动端 ActionSheet 操作处理
  const handleMobileAction = useCallback(
    (action: ContextMenuAction) => {
      if (!mobileActionSheet) return;
      const { assetId } = mobileActionSheet;
      setMobileActionSheet(null);

      switch (action) {
        case "view":
          router.push(ROUTES.assetDetail(assetId));
          break;
        case "edit":
          router.push(`/editor?assetId=${assetId}`);
          break;
        case "add-to-album":
          setAlbumTargetIds(selection.has(assetId) ? Array.from(selection) : [assetId]);
          setAlbumPickerOpen(true);
          break;
        case "generate-links":
          router.push(`/links?selected=${assetId}`);
          break;
        case "delete":
          // 移动端需要二次确认
          setMobileDeleteTarget(assetId);
          break;
      }
    },
    [mobileActionSheet, router, selection]
  );

  // 移动端确认删除
  const handleMobileDeleteConfirm = useCallback(() => {
    if (!mobileDeleteTarget) return;
    const id = mobileDeleteTarget;
    setMobileDeleteTarget(null);
    deleteAsset(id)
      .then(() => {
        setSelection((prev) => {
          const n = new Set(prev);
          n.delete(id);
          return n;
        });
        onDeleted?.();
      })
      .catch(() => {});
  }, [mobileDeleteTarget, onDeleted]);

  const mobileActionSheetItems: ActionSheetItem[] = useMemo(
    () => [
      { key: "view", label: t("common:mediaGrid.viewLarge"), icon: <Eye size={20} />, onClick: () => handleMobileAction("view") },
      { key: "edit", label: t("common:mediaGrid.editImage"), icon: <Edit3 size={20} />, onClick: () => handleMobileAction("edit") },
      { key: "add-to-album", label: t("common:albums.addToAlbum"), icon: <FolderPlus size={20} />, onClick: () => handleMobileAction("add-to-album") },
      { key: "generate-links", label: t("common:mediaGrid.generateLinks"), icon: <Link2 size={20} />, onClick: () => handleMobileAction("generate-links") },
      { key: "delete", label: t("common:common.delete"), icon: <Trash2 size={20} />, danger: true, onClick: () => handleMobileAction("delete") },
    ],
    [handleMobileAction, t]
  );

  // ---- 虚拟滚动（windowing）：仅渲染视口附近的分组，万级图片 DOM 受控 ----
  const scrollRef = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewportHeight, setViewportHeight] = useState(800);
  const [containerWidth, setContainerWidth] = useState(0);
  const [viewportWidth, setViewportWidth] = useState(0);

  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    const update = () => {
      setViewportHeight(el.clientHeight);
      setContainerWidth(el.clientWidth);
    };
    update();
    const observer = new ResizeObserver(update);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const update = () => setViewportWidth(window.innerWidth);
    update();
    window.addEventListener("resize", update);
    return () => window.removeEventListener("resize", update);
  }, []);

  const handleScroll = useCallback(
    (e: React.UIEvent<HTMLDivElement>) => {
      const el = e.currentTarget;
      setScrollTop(el.scrollTop);
      if (loading || !hasMore) return;
      const { scrollHeight, clientHeight } = el;
      if (scrollHeight - el.scrollTop - clientHeight < 800) onLoadMore();
    },
    [loading, hasMore, onLoadMore]
  );

  // 每行高度 = 单元格宽 + 行间距；单元格宽由容器宽度与列数推算。
  const cols = columnCount(viewportWidth, zoom, density);
  const cellW = useMemo(() => {
    if (containerWidth <= 0) return 0;
    return Math.max(0, (containerWidth - PADDING_X - (cols - 1) * GRID_GAP) / cols);
  }, [containerWidth, cols]);
  const rowH = cellW + GRID_GAP;

  // 每个分组的预估高度（吸顶头 + 行数 * 行高），并累计偏移量。
  const layout = useMemo(() => {
    const offsets: number[] = [];
    let acc = 0;
    for (const group of groups) {
      offsets.push(acc);
      const rows = cellW > 0 ? Math.ceil(group.assets.length / cols) : group.assets.length;
      acc += SECTION_HEADER_H + rows * (cellW > 0 ? rowH : 120);
    }
    return { offsets, total: acc };
  }, [groups, cols, cellW, rowH]);

  const OVERSCAN = 1;
  const visibleRange = useMemo(() => {
    if (groups.length === 0) return [0, -1];
    const top = scrollTop - OVERSCAN * (SECTION_HEADER_H + 4 * rowH);
    const bottom = scrollTop + viewportHeight + OVERSCAN * (SECTION_HEADER_H + 4 * rowH);
    const heights = groups.map((group) => {
      const rows = cellW > 0 ? Math.ceil(group.assets.length / cols) : group.assets.length;
      return SECTION_HEADER_H + rows * (cellW > 0 ? rowH : 120);
    });
    const endOffsets = layout.offsets.map((o, i) => o + heights[i]);
    let start = 0;
    while (start < groups.length && endOffsets[start] < top) start++;
    let end = start;
    while (end < groups.length && layout.offsets[end] <= bottom) end++;
    return [Math.max(0, start - OVERSCAN), Math.min(groups.length - 1, end + OVERSCAN)] as const;
  }, [groups, layout, scrollTop, viewportHeight, cols, cellW, rowH]);

  const clearSelection = useCallback(() => setSelection(new Set()), []);
  const hasSelection = selection.size > 0;

  // 扁平化所有 asset 用于 Shift 范围选择
  const allAssetsFlat = useMemo(() => groups.flatMap((g) => g.assets), [groups]);

  // 导航到详情页：携带当前浏览顺序中的 prev/next 资产 ID，
  // 供详情页左右切换（←/→ 键与侧边按钮）。
  const handleNavigate = useCallback((assetId: string) => {
    const idx = allAssetsFlat.findIndex((a) => a.id === assetId);
    const prev = idx > 0 ? allAssetsFlat[idx - 1].id : undefined;
    const next = idx >= 0 && idx < allAssetsFlat.length - 1 ? allAssetsFlat[idx + 1].id : undefined;
    const qs = new URLSearchParams();
    if (prev) qs.set("prev", prev);
    if (next) qs.set("next", next);
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    router.push(`${ROUTES.assetDetail(assetId)}${suffix}`);
  }, [router, allAssetsFlat]);

  // 右键菜单触发
  const handleContextMenu = useCallback((e: React.MouseEvent, assetId: string) => {
    setContextMenu({ x: e.clientX, y: e.clientY, assetId });
  }, []);

  // 右键菜单操作处理
  const handleContextAction = useCallback((action: ContextMenuAction) => {
    setContextMenu(null);
    if (!contextMenu) return;
    const { assetId } = contextMenu;
    switch (action) {
      case "view":
        router.push(ROUTES.assetDetail(assetId));
        break;
      case "edit":
        router.push(`/editor?assetId=${assetId}`);
        break;
      case "add-to-album":
        // 若右键的这张照片已在多选集合中，则把整批选中的一起加入相册
        setAlbumTargetIds(selection.has(assetId) ? Array.from(selection) : [assetId]);
        setAlbumPickerOpen(true);
        break;
      case "generate-links":
        router.push(`/links?selected=${assetId}`);
        break;
      case "delete":
        deleteAsset(assetId).then(() => { setSelection((prev) => { const n = new Set(prev); n.delete(assetId); return n; }); onDeleted?.(); }).catch(() => {});
        break;
    }
  }, [contextMenu, router, onDeleted, selection]);

  // Shift 范围选择：以 lastToggledRef 为起点，当前点击为终点，批量选中
  const toggleSelect = useCallback((id: string, shiftKey?: boolean) => {
    setSelection((prev) => {
      if (shiftKey && lastToggledRef.current) {
        const startIdx = allAssetsFlat.findIndex((a) => a.id === lastToggledRef.current);
        const endIdx = allAssetsFlat.findIndex((a) => a.id === id);
        if (startIdx === -1 || endIdx === -1) return prev;
        const [from, to] = startIdx < endIdx ? [startIdx, endIdx] : [endIdx, startIdx];
        const rangeIds = allAssetsFlat.slice(from, to + 1).map((a) => a.id);
        const next = new Set(prev);
        rangeIds.forEach((rid) => next.add(rid));
        return next;
      }
      lastToggledRef.current = id;
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, [allAssetsFlat]);

  async function handleDeleteSelected() {
    if (!hasSelection || deleting) return;
    setDeleteDialogOpen(false);
    setDeleting(true);
    setDeleteError("");
    try {
      await Promise.all(Array.from(selection).map((id) => deleteAsset(id)));
      clearSelection();
      onDeleted?.();
    } catch {
      setDeleteError(t("common:mediaGrid.batchDeleteFailed"));
    } finally {
      setDeleting(false);
    }
  }

  async function handleExportSelected() {
    if (!hasSelection || exporting) return;
    setExporting(true);
    try {
      const baseUrl = typeof window !== "undefined" ? window.location.origin : "";
      await exportAssets(Array.from(selection), baseUrl);
    } catch {
      // exportAssets handles errors internally
    } finally {
      setExporting(false);
    }
  }

  // 批量复制链接：按所选格式拼接并写入剪贴板；URL 走 mediaUrl（沿用审核闸门口径：
  // 未过审资产只给后端代理链接，不发 CDN/桶直链）。
  const handleCopyLinks = useCallback(
    async (format: LinkFormat) => {
      if (!hasSelection || copyingLinks) return;
      setCopyingLinks(true);
      try {
        const byId = new Map(allAssetsFlat.map((a) => [a.id, a]));
        const urls = await Promise.all(
          Array.from(selection).map(async (id) => {
            const asset = byId.get(id);
            if (!asset) return null;
            const url = await mediaUrl(asset.object_key, asset.storage_config_id, asset.moderation_status);
            return formatLink(format, url, asset.original_name, isVideoKey(asset.original_name));
          })
        );
        const lines = urls.filter((line): line is string => Boolean(line));
        if (lines.length === 0) return;
        await navigator.clipboard.writeText(lines.join("\n"));
        toast.success(t("common.copiedN", { count: lines.length }));
      } catch {
        toast.error(t("errors:unknown"));
      } finally {
        setCopyingLinks(false);
      }
    },
    [hasSelection, copyingLinks, allAssetsFlat, selection, toast, t]
  );

  // 全选 / 取消全选（基于当前已加载的全部照片）
  const allSelected = allAssetsFlat.length > 0 && selection.size === allAssetsFlat.length;
  const handleToggleAll = useCallback(() => {
    setSelection(allSelected ? new Set() : new Set(allAssetsFlat.map((a) => a.id)));
  }, [allSelected, allAssetsFlat]);

  // 打开"加入相册"弹窗（用于多选批量添加）
  const handleOpenAlbumPicker = useCallback(() => {
    if (!hasSelection) return;
    setAlbumTargetIds(Array.from(selection));
    setAlbumPickerOpen(true);
  }, [hasSelection, selection]);

  const renderGroup = (group: TimelineGroup) => (
    <section key={group.date}>
      <SectionHeader date={group.date} />
      {/* gap/px 必须与 GRID_GAP / PADDING_X 保持一致，否则虚拟滚动高度计算会偏移 */}
      <div className="grid gap-2 px-4" style={{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` }}>
        {group.assets.map((asset) => (
          <AssetThumb
            key={asset.id}
            asset={asset}
            selected={selection.has(asset.id)}
            selectionActive={selectionActive}
            onToggleSelect={toggleSelect}
            onContextMenu={handleContextMenu}
            onNavigate={handleNavigate}
            onLongPress={handleMobileLongPress}
          />
        ))}
      </div>
    </section>
  );

  return (
    <div ref={scrollRef} className="relative flex-1 overflow-y-auto overscroll-contain" onScroll={handleScroll}>
      <div style={{ height: layout.total, position: "relative" }}>
        {groups.map((group, index) => {
          // key 需唯一：分页边界可能让同一天出现在两个分组（跨页），故拼接 index。
          const groupKey = `${group.date}-${index}`;
          if (index < visibleRange[0] || index > visibleRange[1]) {
            // 视口外的分组只渲染占位容器（保持滚动条高度），不做真实 DOM。
            const height = layout.offsets[index + 1] !== undefined
              ? layout.offsets[index + 1] - layout.offsets[index]
              : layout.total - layout.offsets[index];
            return <div key={groupKey} style={{ height, position: "absolute", top: layout.offsets[index], left: 0, right: 0 }} aria-hidden />;
          }
          return (
            <div key={groupKey} style={{ position: "absolute", top: layout.offsets[index], left: 0, right: 0 }}>
              {renderGroup(group)}
            </div>
          );
        })}
      </div>
      {loading && (
        <div className="flex items-center justify-center py-12">
          <div className="flex items-center gap-3 text-sm text-muted">
            <div className="h-4 w-4 animate-spin rounded-full border-2 border-accent/30 border-t-accent" />
            {t("common:mediaGrid.loadMore")}
          </div>
        </div>
      )}

      {groups.length > 0 && (
        <div className={`sticky bottom-6 z-30 mx-auto flex w-fit max-w-[calc(100%-24px)] items-center gap-1.5 border border-line bg-surface-raised shadow-lg ${hasSelection ? "flex-wrap rounded-2xl px-3 py-2" : "rounded-full px-1.5 py-1 opacity-75 hover:opacity-100"}`}>
          <button
            onClick={handleToggleAll}
            className="inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[13px] font-medium text-foreground transition hover:bg-surface"
          >
            <Check size={14} className={allSelected ? "text-accent" : ""} strokeWidth={allSelected ? 3 : 2} />
            {allSelected ? t("common:mediaGrid.clearSelection") : t("common:mediaGrid.selectAll")}
          </button>
          {hasSelection && (
            <>
              <div className="h-5 w-px bg-line" />
              <span className="px-1 text-sm font-medium text-foreground">{t("common:mediaGrid.selectedCount", { n: selection.size })}</span>
              <button
                onClick={clearSelection}
                className="flex h-9 w-9 items-center justify-center rounded-full text-muted transition hover:bg-surface hover:text-foreground"
                aria-label={t("common:mediaGrid.clearSelectionAria")}
              >
                <X size={16} />
              </button>
              <button
                onClick={handleOpenAlbumPicker}
                className="inline-flex items-center gap-1.5 rounded-full bg-accent px-4 py-2 text-sm font-medium text-white transition hover:brightness-110"
              >
                <FolderPlus size={15} /> {t("common:albums.addToAlbum")}
              </button>
              <button
                onClick={handleExportSelected}
                disabled={exporting}
                className="inline-flex items-center gap-1.5 rounded-full bg-surface px-4 py-2 text-sm font-medium text-foreground transition hover:bg-line disabled:opacity-50"
              >
                <Download size={15} /> {exporting ? t("common:mediaGrid.exporting") : t("common:mediaGrid.exportCsv")}
              </button>
              <Menu
                align="start"
                ariaLabel={t("common.copyLink")}
                trigger={
                  <button
                    disabled={copyingLinks}
                    className="inline-flex items-center gap-1.5 rounded-full bg-surface px-4 py-2 text-sm font-medium text-foreground transition hover:bg-line disabled:opacity-50"
                  >
                    <Link2 size={15} /> {copyingLinks ? t("common.loading") : t("common.copyLink")}
                  </button>
                }
                items={COPY_LINK_FORMATS.map((f) => ({
                  key: f.key,
                  label: f.label,
                  onSelect: () => void handleCopyLinks(f.key),
                }))}
              />
              <button
                onClick={() => setDeleteDialogOpen(true)}
                disabled={deleting}
                className="inline-flex items-center gap-1.5 rounded-full bg-error px-4 py-2 text-sm font-medium text-white transition hover:brightness-110 disabled:opacity-50"
              >
                <Trash2 size={15} /> {deleting ? t("common:mediaGrid.deleting") : t("common:common.delete")}
              </button>
              {deleteError && <span className="text-xs text-error">{deleteError}</span>}
            </>
          )}
        </div>
      )}
      {/* 右键菜单 */}
      {contextMenu && (
        <AssetContextMenu
          x={contextMenu.x}
          y={contextMenu.y}
          onClose={() => setContextMenu(null)}
          onAction={handleContextAction}
        />
      )}
      <Dialog
        open={deleteDialogOpen}
        title={t("common:mediaGrid.deletePhotosTitle")}
        message={t("common:mediaGrid.deletePhotosMessage", { n: selection.size })}
        onConfirm={handleDeleteSelected}
        onCancel={() => setDeleteDialogOpen(false)}
        variant="danger"
        confirmLabel={t("common:common.delete")}
      />
      <AlbumPicker
        open={albumPickerOpen}
        assetIds={albumTargetIds}
        onClose={() => setAlbumPickerOpen(false)}
        onAdded={(albumName) => toast.success(t("common:mediaGrid.addedToAlbum", { name: albumName }))}
      />
      {/* 移动端长按 ActionSheet */}
      <ActionSheet
        open={mobileActionSheet !== null}
        onClose={() => setMobileActionSheet(null)}
        title={t("common:mediaGrid.actionsTitle")}
        items={mobileActionSheetItems}
      />
      {/* 移动端删除二次确认 */}
      <ConfirmDialog
        open={mobileDeleteTarget !== null}
        title={t("common:viewer.deleteFile")}
        message={t("common:viewer.deleteDialogMessage")}
        onConfirm={handleMobileDeleteConfirm}
        onCancel={() => setMobileDeleteTarget(null)}
        variant="danger"
        confirmLabel={t("common:common.delete")}
      />
    </div>
  );
}
